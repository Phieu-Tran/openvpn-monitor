package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Create VPN: a login picks a cluster ("server/profile") it may see, types an email, and the
// dash POSTs {"email": "..."} to the API an admin set for that cluster (the service on the VPN
// host that issues a VPN and mails it). A cluster without an API cannot create. The call is
// made here, not by the browser: only the dash needs a route to the APIs. Everyone is told
// why a request failed (no API set, the API's HTTP status, no answer); an API's address and
// the text it answered are for admins only. Each cluster has its own minute: after a VPN is
// created in one, the next in that cluster has to wait, whoever asks.

const (
	issueEvery = time.Minute
	issueKey   = "vpn_issue_url:" // + cluster, in settings
)

type issuer struct {
	store    *store
	clusters func() []string // the clusters the agents report
	client   *http.Client
	mu       sync.Mutex // one request at a time: the once-a-minute check and the call are one step
}

func newIssuer(st *store, clusters func() []string) *issuer {
	return &issuer{store: st, clusters: clusters, client: &http.Client{
		Timeout: 20 * time.Second,
		// A redirect would turn the POST into a GET somewhere else: show it as the answer instead.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (i *issuer) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/vpn-issue", i.state)
	mux.HandleFunc("POST /api/vpn-issue", i.issue)
	mux.HandleFunc("POST /api/admin/vpn-issue", i.setURL)
}

// vpnIssue is one request made on the Create VPN page.
type vpnIssue struct {
	ID      int64     `json:"id"`
	T       time.Time `json:"t"`
	User    string    `json:"user"`
	Cluster string    `json:"cluster"`
	Email   string    `json:"email"`
	OK      bool      `json:"ok"`
	Detail  string    `json:"detail"` // the API's HTTP status, or why it was not called; never its address
}

// issueCluster is a cluster on the Create VPN page.
type issueCluster struct {
	Cluster string `json:"cluster"`
	Wait    int    `json:"wait"`          // seconds until the next VPN may be created there
	Set     bool   `json:"set"`           // an API is set
	URL     string `json:"url,omitempty"` // the API's address: admins only
}

// wait is how many seconds are left until the next VPN may be created in cluster.
func (i *issuer) wait(cluster string) (int, error) {
	last, err := i.store.lastIssue(cluster)
	left := time.Until(time.Unix(last, 0).Add(issueEvery))
	return max(0, int((left+time.Second-1)/time.Second)), err
}

// state: the clusters the login may create in (an admin: every cluster the agents report or
// that has an API, with the API's address) and the last requests (an admin: everyone's; a
// user: its own).
func (i *issuer) state(w http.ResponseWriter, r *http.Request) {
	u := who(r)
	apis, err := i.store.settings(issueKey)
	if !check(w, r, err) {
		return
	}
	names, only := u.scope().allow, u.Name
	if u.admin() {
		names, only = slices.AppendSeq(i.clusters(), maps.Keys(apis)), ""
	}
	names = slices.Clone(names)
	slices.Sort(names)
	clusters := []issueCluster{}
	for _, c := range slices.Compact(names) {
		wait, err := i.wait(c)
		if !check(w, r, err) {
			return
		}
		ic := issueCluster{Cluster: c, Wait: wait, Set: apis[c] != ""}
		if u.admin() {
			ic.URL = apis[c]
		}
		clusters = append(clusters, ic)
	}
	list, err := i.store.issues(r.Context(), only)
	if !check(w, r, err) {
		return
	}
	writeJSON(w, map[string]any{"clusters": clusters, "every": int(issueEvery / time.Second), "issues": list})
}

func validCluster(c string) bool {
	sv, profile, ok := strings.Cut(c, "/")
	return ok && sv != "" && profile != "" && len(c) <= 200
}

// setURL (admins) sets the API of one cluster; an empty address takes it away.
func (i *issuer) setURL(w http.ResponseWriter, r *http.Request) {
	var in struct{ Cluster, URL string }
	if !readJSON(w, r, &in) {
		return
	}
	if !validCluster(in.Cluster) {
		jsonError(w, http.StatusBadRequest, "cluster: want server/profile")
		return
	}
	api := strings.TrimSpace(in.URL)
	if u, err := url.Parse(api); api != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
		jsonError(w, http.StatusBadRequest, "want the API's address, like http://<host>:8089/api/vpn/issue")
		return
	}
	if err := i.store.setSetting(issueKey+in.Cluster, api); err != nil {
		jsonError(w, http.StatusInternalServerError, "not saved: "+err.Error())
		return
	}
	log.Printf("vpn: %s set the API of %s to %q", who(r).Name, in.Cluster, api)
	writeJSON(w, map[string]string{})
}

// issue answers {"ok", "status", "wait"}: status is the API's HTTP status or why it was not
// called. An admin also gets "response", what the API (or the failed connection) said.
func (i *issuer) issue(w http.ResponseWriter, r *http.Request) {
	var in struct{ Cluster, Email string }
	if !readJSON(w, r, &in) {
		return
	}
	u := who(r)
	sv, profile, _ := strings.Cut(in.Cluster, "/")
	if !validCluster(in.Cluster) || !u.scope().has(sv, profile) {
		jsonError(w, http.StatusForbidden, "not a cluster of this login")
		return
	}
	email := strings.TrimSpace(in.Email)
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 {
		jsonError(w, http.StatusBadRequest, "not an email address")
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	wait, err := i.wait(in.Cluster)
	if !check(w, r, err) {
		return
	}
	if wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprint(wait))
		jsonError(w, http.StatusTooManyRequests, fmt.Sprintf("one VPN a minute per cluster: wait %d s", wait))
		return
	}
	api, err := i.store.setting(issueKey + in.Cluster)
	if !check(w, r, err) {
		return
	}
	ok, status, answer := false, "no API set for this cluster", ""
	if api != "" {
		// The API may take longer than the server's write timeout.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(i.client.Timeout + 10*time.Second))
		body, _ := json.Marshal(map[string]string{"email": email})
		// not the request's context: a browser that goes away must not hide what the API did
		resp, err := i.client.Post(api, "application/json", bytes.NewReader(body))
		if err != nil {
			status, answer = "no answer from the API", err.Error()
		} else {
			text, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			ok, status, answer = resp.StatusCode/100 == 2, resp.Status, strings.ToValidUTF8(string(text), "?")
		}
	}
	log.Printf("vpn: %s asked for %s in %s: %s", u.Name, email, in.Cluster, status)
	// The answer itself is not kept: it may carry the VPN's keys.
	if err := i.store.addIssue(u.Name, in.Cluster, email, ok, status); err != nil {
		i.store.failed(fmt.Errorf("vpn issue: %w", err))
	}
	out := map[string]any{"ok": ok, "status": status}
	out["wait"], _ = i.wait(in.Cluster)
	if u.admin() {
		out["response"] = answer // may name the address (a failed connection does)
	}
	writeJSON(w, out)
}

func (s *store) setting(k string) (v string, err error) {
	if err = s.db.QueryRow("SELECT v FROM settings WHERE k = ?", k).Scan(&v); errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v, err
}

// settings returns the settings whose key starts with prefix, keyed by the rest of it.
func (s *store) settings(prefix string) (map[string]string, error) {
	rows, err := s.db.Query("SELECT substr(k, ?), v FROM settings WHERE substr(k, 1, ?) = ?", len(prefix)+1, len(prefix), prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// setSetting keeps v under k; an empty v removes it.
func (s *store) setSetting(k, v string) (err error) {
	if v == "" {
		_, err = s.db.Exec("DELETE FROM settings WHERE k = ?", k)
	} else {
		_, err = s.db.Exec("INSERT OR REPLACE INTO settings VALUES (?, ?)", k, v)
	}
	return err
}

func (s *store) addIssue(user, cluster, email string, ok bool, detail string) error {
	_, err := s.db.Exec("INSERT INTO vpn_issues (t, user, cluster, email, ok, detail) VALUES (unixepoch(), ?, ?, ?, ?, ?)", user, cluster, email, ok, detail)
	return err
}

// lastIssue is when the last VPN was created in cluster (unix seconds, 0 = never). A request
// that failed does not count: it may be tried again at once.
func (s *store) lastIssue(cluster string) (t int64, err error) {
	err = s.db.QueryRow("SELECT coalesce(max(t), 0) FROM vpn_issues WHERE ok = 1 AND cluster = ?", cluster).Scan(&t)
	return t, err
}

// issues returns the newest requests first, of one login or of all (""). ponytail: last 200, no paging.
func (s *store) issues(ctx context.Context, user string) ([]vpnIssue, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rowid, t, user, cluster, email, ok, detail FROM vpn_issues
		WHERE ? = '' OR user = ? ORDER BY t DESC, rowid DESC LIMIT 200`, user, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []vpnIssue{}
	for rows.Next() {
		var v vpnIssue
		var t int64
		if err := rows.Scan(&v.ID, &t, &v.User, &v.Cluster, &v.Email, &v.OK, &v.Detail); err != nil {
			return nil, err
		}
		v.T = time.Unix(t, 0)
		out = append(out, v)
	}
	return out, rows.Err()
}
