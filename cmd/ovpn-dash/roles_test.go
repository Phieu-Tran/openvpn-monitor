package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ovpn-dash/internal/mgmt"
)

// site is a dash with an admin "root", behind its login.
type site struct {
	t *testing.T
	h http.Handler
	a *auth
}

func newSite(t *testing.T, routes func(*http.ServeMux)) *site {
	t.Helper()
	file := filepath.Join(t.TempDir(), "users")
	if err := setPassword(file, "root", strings.NewReader("secret-root\n")); err != nil {
		t.Fatal(err)
	}
	a := newAuth(file)
	mux := http.NewServeMux()
	a.routes(mux)
	routes(mux)
	return &site{t, a.wrap(mux), a}
}

func (s *site) do(c *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

func (s *site) login(user, pw string) *http.Cookie {
	s.t.Helper()
	w := s.do(nil, "POST", "/api/login", `{"user":"`+user+`","password":"`+pw+`"}`)
	if w.Code != 200 {
		s.t.Fatalf("login %s: %d %s", user, w.Code, w.Body)
	}
	return w.Result().Cookies()[0]
}

// An admin adds a user who may see one cluster; everything that user is served stays inside it.
func TestRolesAndClusters(t *testing.T) {
	st := open(t, t.TempDir(), 90*24*time.Hour, 0)
	// server a: profiles all-dev (u1) and sale (u2, with traffic); server b: sale (u3)
	var live agentResp
	for i, c := range []struct{ server, profile string }{{"a", "all-dev"}, {"a", "sale"}, {"b", "sale"}} {
		cid := uint64(i + 1)
		live.Instances = append(live.Instances, agentInstance{Server: c.server, Name: "udp-" + c.profile, Profile: c.profile, Proto: "udp", Up: true,
			Sessions: []agentSession{{Client: mgmt.Client{CN: "u" + string(rune('0'+cid)), CID: cid, RealIP: "203.0.113.1", VPNIP: "10.8.0." + string(rune('0'+cid)),
				ConnectedSince: time.Now().Add(-time.Minute)}, RateRx: 100}}})
	}
	st.observe(live, time.Now())
	if err := st.addFlows("a", []agentFlow{{T: time.Now().Unix() / 60 * 60, Src: "10.8.0.2", Dst: "192.0.2.10", Port: 22, Proto: "tcp", First: time.Now().Unix(), Last: time.Now().Unix(), N: 1},
		{T: time.Now().Unix() / 60 * 60, Src: "10.8.0.1", Dst: "192.0.2.11", Port: 22, Proto: "tcp", First: time.Now().Unix(), Last: time.Now().Unix(), N: 1}}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	p := &poller{code: 200, live: liveResp{Servers: []liveServer{{Name: "a", OK: true}, {Name: "b", OK: true}}, Instances: live.Instances},
		servers: []*server{{name: "a", base: "http://192.0.2.1:9177"}, {name: "b", base: "http://192.0.2.2:9177"}}}
	p.body, _ = json.Marshal(p.live)
	s := newSite(t, func(mux *http.ServeMux) {
		(&api{store: st}).routes(mux)
		mux.HandleFunc("GET /api/sessions", p.serve)
	})
	root := s.login("root", "secret-root")

	// only admins manage logins; the last admin stays one
	for body, want := range map[string]int{
		`{"name":"lan","password":"secret-lan","role":"user","allow":["a/sale"]}`: 200,
		`{"name":"x y","password":"secret-xy","role":"user"}`:                     400, // name
		`{"name":"tam","password":"short","role":"user"}`:                         400, // password
		`{"name":"tam","password":"secret-tam","role":"boss"}`:                    400, // role
		`{"name":"tam","password":"secret-tam","role":"user","allow":["sale"]}`:   400, // not server/profile
		`{"name":"root","role":"user"}`:                                           400, // the last admin
		`{"name":"root","delete":true}`:                                           400,
	} {
		if w := s.do(root, "POST", "/api/admin/users", body); w.Code != want {
			t.Errorf("%s: %d %s, want %d", body, w.Code, w.Body, want)
		}
	}
	lan := s.login("lan", "secret-lan")
	if w := s.do(lan, "GET", "/api/me", ""); !strings.Contains(w.Body.String(), `"role":"user","user":"lan"`) || !strings.Contains(w.Body.String(), `"allow":["a/sale"]`) {
		t.Fatalf("me: %s", w.Body)
	}
	for _, path := range []string{"/api/admin/users", "/api/admin/dash-logins"} {
		if w := s.do(lan, "GET", path, ""); w.Code != 403 {
			t.Errorf("user GET %s: %d", path, w.Code)
		}
	}
	if w := s.do(lan, "POST", "/api/admin/users", `{"name":"lan","role":"admin"}`); w.Code != 403 {
		t.Fatalf("user made itself admin: %d", w.Code)
	}
	if w := s.do(root, "GET", "/api/admin/users", ""); !strings.Contains(w.Body.String(), `{"name":"lan","role":"user","allow":["a/sale"]}`) || strings.Contains(w.Body.String(), "hash") {
		t.Fatalf("users: %s", w.Body)
	}

	// what lan is served: u2 only, never u1 (other profile) or u3 (same profile, other server)
	from := "?from=" + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for _, path := range []string{"/api/sessions", "/api/history" + from, "/api/history.csv" + from, "/api/users" + from, "/api/user" + from + "&cn=u1",
		"/api/user" + from + "&cn=u2", "/api/access" + from, "/api/probes" + from, "/api/unstable?min=2", "/api/facets", "/api/series" + from, "/api/heatmap" + from} {
		mine, all := s.do(lan, "GET", path, "").Body.String(), s.do(root, "GET", path, "").Body.String()
		if strings.Contains(mine, "u1") || strings.Contains(mine, "u3") || strings.Contains(mine, "all-dev") || strings.Contains(mine, `"b"`) || strings.Contains(mine, "192.0.2.11") {
			t.Errorf("user GET %s leaks: %s", path, mine)
		}
		if strings.Contains(path, "cn=u1") || strings.Contains(path, "probes") || strings.Contains(path, "unstable") || strings.Contains(path, "heatmap") {
			continue // nothing of lan's to show there
		}
		if !strings.Contains(mine, "u2") && !strings.Contains(mine, "sale") {
			t.Errorf("user GET %s shows nothing of a/sale: %s", path, mine)
		}
		if !strings.Contains(all, "all-dev") && !strings.Contains(path, "cn=") {
			t.Errorf("admin GET %s: %s", path, all)
		}
	}
	// charts: lan's sessions without the server's traffic; the admin's are whole
	for c, want := range map[*http.Cookie]string{lan: `"online":{"sale":1},"servers":{"a":1},"up":0,"total":0,"rx":0,"tx":0`,
		root: `"online":{"all-dev":1,"sale":2},"servers":{"a":2,"b":1},"up":3,"total":3,"rx":300,"tx":0`} {
		if w := s.do(c, "GET", "/api/series"+from, ""); !strings.Contains(w.Body.String(), want) {
			t.Errorf("series: %s, want %s", w.Body, want)
		}
	}
	if cells, err := st.heatmap(context.Background(), time.Now().Add(-time.Hour), time.Now(), "", scope{allow: []string{"a/sale"}}); err != nil || len(cells) != 1 || cells[0].Max != 1 {
		t.Fatalf("heatmap: %+v %v", cells, err)
	}
	if _, pts, err := st.series(context.Background(), time.Now().Add(-time.Hour), time.Now(), "", scope{}, 360); err != nil || len(pts) != 1 || len(pts[0].Online) != 0 {
		t.Fatalf("series, no cluster: %+v %v", pts, err)
	}

	// a change of clusters applies at once, to the session lan already has
	s.do(root, "POST", "/api/admin/users", `{"name":"lan","role":"user","allow":[]}`)
	if w := s.do(lan, "GET", "/api/history"+from, ""); w.Code != 200 || strings.Contains(w.Body.String(), "u2") {
		t.Fatalf("no cluster left: %d %s", w.Code, w.Body)
	}
	// lan's own new password keeps this browser logged in and ends the old cookie
	if w := s.do(lan, "POST", "/api/password", `{"old":"nope","new":"secret-lan2"}`); w.Code != 400 {
		t.Fatalf("wrong current password: %d", w.Code)
	}
	w := s.do(lan, "POST", "/api/password", `{"old":"secret-lan","new":"secret-lan2"}`)
	if w.Code != 200 || len(w.Result().Cookies()) != 1 {
		t.Fatalf("password: %d %s", w.Code, w.Body)
	}
	if s.do(lan, "GET", "/api/facets", "").Code != 401 || s.do(w.Result().Cookies()[0], "GET", "/api/facets", "").Code != 200 {
		t.Fatal("password change: old cookie still good, or new one not")
	}
	// -passwd keeps a user a user; a line written by 0.1.13 is an admin
	if err := setPassword(s.a.file, "lan", strings.NewReader("secret-lan3\n")); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.a.find("lan"); u.admin() || u.Allow == nil || !u.check("secret-lan3") {
		t.Fatalf("-passwd on a user: %+v", u)
	}
	if u, _ := s.a.find("root"); !u.admin() {
		t.Fatal("root is not an admin")
	}
	s.do(root, "POST", "/api/admin/users", `{"name":"lan","delete":true}`)
	if _, ok := s.a.find("lan"); ok {
		t.Fatal("lan not deleted")
	}
}

// Each cluster has its own API. A login creates VPNs in the clusters it may see and is told
// why one failed; only admins see an API's address or the text it answered.
func TestCreateVPN(t *testing.T) {
	var got []string
	status := 200
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type")+" "+string(b))
		w.WriteHeader(status)
		io.WriteString(w, `{"message":"sent"}`)
	}))
	defer upstream.Close()
	st := open(t, t.TempDir(), 90*24*time.Hour, 0)
	s := newSite(t, newIssuer(st, func() []string { return []string{"a/sale", "a/dev", "b/sale"} }).routes)
	root := s.login("root", "secret-root")
	s.do(root, "POST", "/api/admin/users", `{"name":"lan","password":"secret-lan","role":"user","allow":["a/sale","a/dev"]}`)
	lan := s.login("lan", "secret-lan")
	type view struct {
		Clusters []issueCluster
		Issues   []vpnIssue
	}
	state := func(c *http.Cookie) (v view, raw string) {
		raw = s.do(c, "GET", "/api/vpn-issue", "").Body.String()
		json.Unmarshal([]byte(raw), &v)
		return v, raw
	}
	issue := func(c *http.Cookie, cluster, email string) *httptest.ResponseRecorder {
		return s.do(c, "POST", "/api/vpn-issue", `{"cluster":"`+cluster+`","email":"`+email+`"}`)
	}

	// only admins set an API, one per cluster
	api := upstream.URL + "/sale/issue"
	if w := s.do(lan, "POST", "/api/admin/vpn-issue", `{"cluster":"a/sale","url":"`+api+`"}`); w.Code != 403 {
		t.Fatalf("user set an API: %d", w.Code)
	}
	for body, want := range map[string]int{`{"cluster":"a/sale","url":"ftp://x"}`: 400, `{"cluster":"sale","url":"` + api + `"}`: 400,
		`{"cluster":"a/sale","url":"` + api + `"}`: 200, `{"cluster":"old/gone","url":"` + api + `"}`: 200} {
		if w := s.do(root, "POST", "/api/admin/vpn-issue", body); w.Code != want {
			t.Errorf("set API %s: %d %s", body, w.Code, w.Body)
		}
	}
	// an admin: every cluster reported or set, with its API; a user: its own, set or not, no address
	v, raw := state(root)
	if len(v.Clusters) != 4 || v.Clusters[1].Cluster != "a/sale" || v.Clusters[1].URL != api || v.Clusters[0].Set || v.Clusters[3].Cluster != "old/gone" {
		t.Fatalf("admin sees %s", raw)
	}
	if v, raw := state(lan); len(v.Clusters) != 2 || v.Clusters[0].Cluster != "a/dev" || v.Clusters[0].Set || !v.Clusters[1].Set || strings.Contains(raw, "url") || strings.Contains(raw, "127.0.0.1") {
		t.Fatalf("user sees %s", raw)
	}

	for _, bad := range []string{"", "sale1", "Sale <sale1@example.com>", "a@b.c, d@e.f"} {
		if w := issue(lan, "a/sale", bad); w.Code != 400 {
			t.Errorf("email %q: %d", bad, w.Code)
		}
	}
	// not lan's cluster, whether it exists or not
	for _, c := range []string{"b/sale", "old/gone", "x", ""} {
		if w := issue(lan, c, "sale1@example.com"); w.Code != 403 || len(got) != 0 {
			t.Errorf("cluster %q: %d %s", c, w.Code, w.Body)
		}
	}
	// failed: a user is told why (no API set, the API's status), an admin also what the API said
	status = 500
	for c, want := range map[string]string{"a/dev": `{"ok":false,"status":"no API set for this cluster","wait":0}`,
		"a/sale": `{"ok":false,"status":"500 Internal Server Error","wait":0}`} {
		if w := issue(lan, c, "sale1@example.com"); w.Code != 200 || strings.TrimSpace(w.Body.String()) != want {
			t.Fatalf("%s for a user: %d %s", c, w.Code, w.Body)
		}
	}
	if w := issue(root, "a/sale", "sale1@example.com"); !strings.Contains(w.Body.String(), "500") || !strings.Contains(w.Body.String(), "sent") {
		t.Fatalf("refused, for an admin: %s", w.Body)
	}
	// created: a user learns that, not the text the API answered
	status = 200
	if w := issue(lan, "a/sale", "sale1@example.com"); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"ok":true,"status":"200 OK","wait":60}` {
		t.Fatalf("issue: %d %s", w.Code, w.Body)
	}
	if len(got) != 3 || got[2] != `POST /sale/issue application/json {"email":"sale1@example.com"}` {
		t.Fatalf("the API got %q", got)
	}
	// once a minute per cluster, whoever asks; another cluster is not held up
	if w := issue(root, "a/sale", "sale2@example.com"); w.Code != 429 || len(got) != 3 {
		t.Fatalf("second in the minute: %d %s", w.Code, w.Body)
	}
	s.do(root, "POST", "/api/admin/vpn-issue", `{"cluster":"b/sale","url":"`+upstream.URL+`/b"}`)
	if w := issue(root, "b/sale", "sale2@example.com"); w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) || len(got) != 4 {
		t.Fatalf("other cluster: %d %s", w.Code, w.Body)
	}
	if v, raw := state(root); v.Clusters[1].Wait < 55 || v.Clusters[0].Wait != 0 || len(v.Issues) != 5 || v.Issues[0].Cluster != "b/sale" || v.Issues[1].Detail != "200 OK" {
		t.Fatalf("admin state: %s", raw)
	}
	if v, raw := state(lan); len(v.Issues) != 3 || v.Clusters[1].Wait < 55 || v.Issues[2].Detail != "no API set for this cluster" && v.Issues[1].Detail != "no API set for this cluster" {
		t.Fatalf("user state: %s", raw)
	}
	st.db.Exec("UPDATE vpn_issues SET t = t - 61")
	if w := issue(root, "a/sale", "sale2@example.com"); w.Code != 200 || len(got) != 5 {
		t.Fatalf("after a minute: %d %s", w.Code, w.Body)
	}
	// the API is down: said so, and its address stays with the admins
	upstream.Close()
	st.db.Exec("UPDATE vpn_issues SET t = t - 61")
	if w := issue(lan, "a/sale", "sale3@example.com"); strings.TrimSpace(w.Body.String()) != `{"ok":false,"status":"no answer from the API","wait":0}` {
		t.Fatalf("API down, user: %s", w.Body)
	}
	if w := issue(root, "a/sale", "sale3@example.com"); !strings.Contains(w.Body.String(), "no answer") || !strings.Contains(w.Body.String(), "127.0.0.1") {
		t.Fatalf("API down, admin: %s", w.Body)
	}
	if _, raw := state(lan); strings.Contains(raw, "127.0.0.1") {
		t.Fatalf("user state names the address: %s", raw)
	}
	// taking the API away turns the cluster off
	s.do(root, "POST", "/api/admin/vpn-issue", `{"cluster":"old/gone","url":""}`)
	if v, raw := state(root); len(v.Clusters) != 3 {
		t.Fatalf("API taken away: %s", raw)
	}
}
