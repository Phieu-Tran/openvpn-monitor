package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseAgents(t *testing.T) {
	got, err := parseAgents(" hn=http://192.0.2.2:9177/ , http://192.0.2.3:9177")
	if err != nil || len(got) != 2 || got[0].name != "hn" || got[0].base != "http://192.0.2.2:9177" || got[1].name != "192.0.2.3" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{"hn=192.0.2.2:9177", "a=http://x:1,a=http://y:1", "a b=http://x:1", "a/b=http://x:1", "ftp://x"} {
		if _, err := parseAgents(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got, _ := parseAgents(""); len(got) != 0 {
		t.Errorf("empty: %+v", got)
	}
}

// two servers whose instances, CNs and client IDs are the same: nothing mixes.
func TestTwoServers(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir(), 90*24*time.Hour, 0)
	both := func(a, b agentResp) agentResp {
		for i := range b.Instances {
			b.Instances[i].Server = "b"
		}
		return agentResp{Instances: append(a.Instances, b.Instances...)}
	}
	s.observe(both(resp(true, 1, 2), resp(true, 1)), at(0))
	s.observe(resp(true, 1), at(1)) // a: u2 left; b's agent did not answer: its u1 stays open
	got := list(t, s, all)
	if len(got) != 3 {
		t.Fatalf("sessions: %+v", got)
	}
	open := map[string]bool{}
	for _, r := range got {
		open[r.Server+"/"+r.CN] = r.Open
		if r.Instance != r.Server+"/openvpn-udp-all-dev-v2" {
			t.Errorf("instance %q", r.Instance)
		}
	}
	if !open["a/u1"] || open["a/u2"] || !open["b/u1"] {
		t.Fatalf("open: %v", open)
	}
	f := all
	f.server = "b"
	if got := list(t, s, f); len(got) != 1 || got[0].Server != "b" {
		t.Errorf("server filter: %+v", got)
	}
	var users []user
	s.eachUser(ctx, all, false, func(u user, _ userTotals) error { users = append(users, u); return nil })
	for _, u := range users {
		if u.CN == "u1" && strings.Join(u.Servers, ",") != "a,b" {
			t.Errorf("u1 servers: %v", u.Servers)
		}
	}
	// a's u1 and b's u1 are the same CN: one user, two sessions
	if err := s.fillCountries(func(ip string) string { return map[string]string{"203.0.113.2": "KH"}[ip] }); err != nil {
		t.Fatal(err)
	}
	if got, err := s.countryUses(ctx, all); err != nil || len(got) != 2 || got[0].Country != "" || got[0].Users != 1 || got[0].Sessions != 2 ||
		got[1].Country != "KH" || got[1].Users != 1 || got[1].Bytes != 600 {
		t.Errorf("countries: %+v %v", got, err)
	}
	if fc, _ := s.facets(ctx); strings.Join(fc.Servers, ",") != "a,b" {
		t.Errorf("facets: %+v", fc)
	}

	// Charts: both servers summed per poll, or one of them.
	_, pts, err := s.series(ctx, at(-1), at(10), "", everything, 360)
	if err != nil || len(pts) != 2 || pts[0].Online["all-dev"] != 3 || pts[0].Servers["a"] != 2 || pts[0].Servers["b"] != 1 || pts[0].Total != 2 {
		t.Fatalf("series: %+v %v", pts, err)
	}
	if _, pts, _ := s.series(ctx, at(-1), at(10), "b", everything, 360); len(pts) != 1 || pts[0].Online["all-dev"] != 1 {
		t.Fatalf("series b: %+v", pts)
	}
	if cells, _ := s.heatmap(ctx, at(-1), at(10), "", everything); len(cells) != 1 || cells[0].Max != 3 {
		t.Fatalf("heatmap: %+v", cells)
	}
}

// A database of ovpn-dash 0.1.4 (one agent) becomes the first server's, and its
// open sessions go on in the same rows.
func TestMigrateServers(t *testing.T) {
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "ovpn-dash.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE sessions (instance TEXT NOT NULL, cid INTEGER NOT NULL, started INTEGER NOT NULL,
		ended INTEGER NOT NULL, cn TEXT NOT NULL, profile TEXT NOT NULL, proto TEXT NOT NULL, real_ip TEXT NOT NULL,
		real_port INTEGER NOT NULL, vpn_ip TEXT NOT NULL, country TEXT NOT NULL DEFAULT '', bytes_rx INTEGER NOT NULL,
		bytes_tx INTEGER NOT NULL, peak REAL NOT NULL, open INTEGER NOT NULL, device TEXT NOT NULL DEFAULT '',
		UNIQUE (instance, cid, started));
		CREATE TABLE samples (t INTEGER PRIMARY KEY, n INTEGER NOT NULL, up INTEGER NOT NULL, total INTEGER NOT NULL,
		rx REAL NOT NULL, tx REAL NOT NULL, online TEXT NOT NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	c := resp(true, 1).Instances[0].Sessions[0]
	if _, err := db.Exec(`INSERT INTO sessions VALUES ('openvpn-udp-all-dev-v2', 1, ?, ?, 'u1', 'all-dev', 'udp', '203.0.113.1', 0, '10.8.0.2', '', 100, 200, 10, 1, '')`,
		c.ConnectedSince.Unix(), at(-1).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO samples VALUES (?, 1, 1, 1, 0, 0, '{"all-dev":1}')`, at(-1).Unix()); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := open(t, dir, 90*24*time.Hour, 0) // first server "a"
	s.observe(resp(true, 1), at(0))
	got := list(t, s, all)
	if len(got) != 1 || got[0].Server != "a" || got[0].Instance != "a/openvpn-udp-all-dev-v2" || !got[0].Open || !got[0].End.Equal(at(0)) {
		t.Fatalf("sessions: %+v", got)
	}
	if _, pts, err := s.series(context.Background(), at(-5), at(5), "a", everything, 360); err != nil || len(pts) != 2 || pts[0].Online["all-dev"] != 1 {
		t.Fatalf("samples: %+v %v", pts, err)
	}
	var idx int
	s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name = 'samples_t' AND tbl_name = 'samples'").Scan(&idx)
	if idx != 1 {
		t.Fatal("index samples_t missing")
	}
}

// One agent answers, one rejects the token: the page gets both servers, the history only the one that answered.
func TestPollerMerge(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r0 := resp(true, 1)
		r0.Instances[0].Server = "" // the agent does not know its name
		r0.AgentVersion = "0.1.4"
		json.NewEncoder(w).Encode(r0)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer bad.Close()

	st := open(t, t.TempDir(), 90*24*time.Hour, 0)
	agents, _ := parseAgents("a=" + good.URL + ",b=" + bad.URL)
	p := &poller{servers: agents, client: good.Client(), store: st, geo: newGeo("", "")}
	p.poll()
	w := httptest.NewRecorder()
	p.serve(w, as(httptest.NewRequest("GET", "/api/sessions", nil), account{Role: roleAdmin}))
	var live liveResp
	if err := json.Unmarshal(w.Body.Bytes(), &live); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(live.Servers) != 2 || !live.Servers[0].OK || live.Servers[0].Version != "0.1.4" || live.Servers[1].OK ||
		!strings.Contains(live.Servers[1].Error, "401") || len(live.Instances) != 1 || live.Instances[0].Server != "a" {
		t.Fatalf("live: %s", w.Body)
	}
	if got := list(t, st, filter{scope: everything, from: time.Now().Add(-time.Hour), to: time.Now(), limit: 10}); len(got) != 1 || got[0].Server != "a" {
		t.Fatalf("history: %+v", got)
	}
	if m := metrics(p.status(), st.status()); !strings.Contains(m, `ovpn_dash_agent_up{server="a"} 1`) || !strings.Contains(m, `ovpn_dash_agent_up{server="b"} 0`) {
		t.Fatalf("metrics:\n%s", m)
	}

	good.Close() // now nobody answers: 502, a's last instances are kept for when one comes back
	p.poll()
	w = httptest.NewRecorder()
	p.serve(w, as(httptest.NewRequest("GET", "/api/sessions", nil), account{Role: roleAdmin}))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "a: agent unreachable") {
		t.Fatalf("all down: %d %s", w.Code, w.Body)
	}
}

// The access log: the dash fetches closed minutes from each agent and names the user by
// the session that had the source VPN IP.
func TestAccessLog(t *testing.T) {
	min := time.Now().Truncate(time.Minute).Add(-2 * time.Minute).Unix()
	var asked []string
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/flows" {
			asked = append(asked, r.URL.Query().Get("since"))
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "skip": []string{"10.8.0.1", "10.8.12.255"}, "flows": []agentFlow{
				{T: min, Src: "10.8.0.2", Dst: "192.0.2.10", Port: 445, Proto: "tcp", First: min + 5, Last: min + 50, N: 12},
				{T: min + 60, Src: "10.8.0.99", Dst: "192.0.2.11", Port: 53, Proto: "udp", First: min + 61, Last: min + 61, N: 1},
				{T: min, Src: "10.8.12.33", Dst: "10.8.12.255", Port: 137, Proto: "udp", First: min, Last: min, N: 9}, // NetBIOS broadcast
				{T: min, Src: "10.8.0.2", Dst: "224.0.0.251", Port: 5353, Proto: "udp", First: min, Last: min, N: 3},  // mDNS
			}})
			return
		}
		json.NewEncoder(w).Encode(resp(true, 1)) // u1 on 10.8.0.2
	}))
	defer agent.Close()
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/flows" {
			http.NotFound(w, r) // agent 0.1.6
			return
		}
		json.NewEncoder(w).Encode(resp(true))
	}))
	defer old.Close()

	st := open(t, t.TempDir(), 90*24*time.Hour, 0)
	agents, _ := parseAgents("a=" + agent.URL + ",b=" + old.URL)
	p := &poller{servers: agents, client: agent.Client(), store: st, geo: newGeo("", "")}
	p.poll()
	p.poll() // the same minutes again (as after a dash restart): replaced, not doubled
	if len(asked) != 2 || asked[0] != "0" || asked[1] != fmt.Sprint(min+60) {
		t.Errorf("since: %v", asked)
	}
	if s := p.status(); s[0].Flows != "on" || s[1].Flows != "off" {
		t.Errorf("status: %+v", s)
	}

	mux := http.NewServeMux()
	(&api{store: st}).routes(mux)
	get := func(url string) (out struct {
		Access  []access      `json:"access"`
		Summary accessSummary `json:"summary"`
	}) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, as(httptest.NewRequest("GET", url, nil), account{Role: roleAdmin}))
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body)
		}
		return out
	}
	all := get("/api/access")
	if len(all.Access) != 2 || all.Summary != (accessSummary{Rows: 2, Connections: 13, Users: 1, Dests: 2}) {
		t.Fatalf("all: %+v", all)
	}
	smb := all.Access[1]
	if smb.CN != "u1" || smb.Profile != "all-dev" || smb.Server != "a" || smb.N != 12 || smb.First.Unix() != min+5 || all.Access[0].CN != "" {
		t.Errorf("rows: %+v", all.Access)
	}
	for url, want := range map[string]int{"/api/access?q=192.0.2.10:445": 1, "/api/access?q=:53": 1, "/api/access?cn=u1": 1,
		"/api/access?proto=udp": 1, "/api/access?server=b": 0, "/api/access?xport=445": 1, "/api/access?port=445": 1, "/api/access?port=443": 0, "/api/access?q=%25": 0, "/api/access?sort=n&dir=asc": 2} {
		if got := get(url); len(got.Access) != want {
			t.Errorf("%s: %d rows", url, len(got.Access))
		}
	}
	// a user's details: per destination
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, as(httptest.NewRequest("GET", "/api/access?cn=u1&dests=1", nil), account{Role: roleAdmin}))
	var d struct{ Destinations []accessDest }
	if json.Unmarshal(w.Body.Bytes(), &d); len(d.Destinations) != 1 || d.Destinations[0].Connections != 12 || d.Destinations[0].Port != 445 {
		t.Errorf("destinations: %s", w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, as(httptest.NewRequest("GET", "/api/access.csv", nil), account{Role: roleAdmin}))
	if body := w.Body.String(); !strings.Contains(body, ",u1,all-dev,a,10.8.0.2,192.0.2.10,445,tcp,12\r\n") {
		t.Errorf("csv: %q", body)
	}
}

func TestNoiseFlows(t *testing.T) {
	for dst, noise := range map[string]bool{"255.255.255.255": true, "239.255.255.250": true, "224.0.0.251": true, "ff02::fb": true,
		"10.8.12.255": false, "192.0.2.1": false, "192.0.2.10": false} { // subnet broadcasts and the host: the agent's skip list
		if noiseFlow(dst) != noise {
			t.Errorf("%s: noise = %v", dst, !noise)
		}
	}
	// multicast rows that 0.1.7 stored go once, on the next start
	dir := t.TempDir()
	s := open(t, dir, 90*24*time.Hour, 0)
	now := time.Now().Unix() / 60 * 60
	insert := func(dst string) {
		if _, err := s.db.Exec("INSERT INTO flows VALUES ('a', ?, '10.8.12.33', ?, 137, 'udp', ?, ?, 1, '', '')", now, dst, now, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, dst := range []string{"255.255.255.255", "239.255.255.250", "ff02::fb", "10.8.12.255", "10.8.12.1", "192.0.2.10"} {
		insert(dst)
	}
	s.db.Exec("DELETE FROM meta WHERE k = 'flows_noise'")
	s.db.Close()
	s = open(t, dir, 90*24*time.Hour, 0)
	left := func() string {
		var out []string
		rows, _ := s.db.Query("SELECT dst FROM flows ORDER BY dst")
		for rows.Next() {
			var d string
			rows.Scan(&d)
			out = append(out, d)
		}
		rows.Close()
		return strings.Join(out, " ")
	}
	if got := left(); got != "10.8.12.1 10.8.12.255 192.0.2.10" {
		t.Errorf("after the multicast cleanup: %v", got)
	}
	// the agent's skip list (its addresses, its subnets' broadcasts) removes the rest, and new rows to them
	skip := []string{"10.8.12.1", "10.8.12.255", "192.0.2.3"}
	if err := s.addFlows("a", []agentFlow{{T: now, Src: "10.8.12.33", Dst: "192.0.2.3", Port: 22, Proto: "tcp", First: now, Last: now, N: 1}}, skip, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := left(); got != "192.0.2.10" {
		t.Errorf("after the skip list: %v", got)
	}
}

// "UNDEF": a connection whose TLS handshake is not done. One that never finishes (a scanner,
// no valid certificate) is logged apart, in probes; a user caught in that second gets their
// name on the next poll, with their access rows, and leaves probes.
func TestUndef(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 90*24*time.Hour, 0)
	// as 0.1.8 left it: u1 (cid 1) stored as UNDEF without a VPN IP, an old scanner session,
	// and u1's access row matched to UNDEF
	tx, _ := s.db.Begin()
	st, _ := tx.Prepare(upsertSQL)
	c := resp(true, 1).Instances[0].Sessions[0]
	upsert(st, record{Server: "a", CN: unauthenticated, Profile: "all-dev", Proto: "udp", Instance: "a/openvpn-udp-all-dev-v2", CID: 1,
		RealIP: c.RealIP, Start: c.ConnectedSince, End: at(0), Open: true})
	upsert(st, record{Server: "a", CN: unauthenticated, Profile: "all-dev", Proto: "udp", Instance: "a/openvpn-udp-all-dev-v2", CID: 99,
		RealIP: "198.51.100.9", Start: at(-30), End: at(-29), Country: "US"})
	tx.Commit()
	m := at(0).Unix() / 60 * 60
	s.addFlows("a", []agentFlow{{T: m, Src: "10.8.0.2", Dst: "192.0.2.10", Port: 27017, Proto: "tcp", First: at(0).Unix() + 5, Last: at(0).Unix() + 5, N: 1}}, nil, at(0))
	s.db.Exec("UPDATE flows SET cn = 'UNDEF'")

	// now: u1 has its name; another connection (cid 2) is still in its handshake
	scanning := true
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/v1/flows" {
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "flows": []agentFlow{}})
			return
		}
		r := resp(true, 1, 2)
		if scanning {
			r.Instances[0].Sessions[1].CN, r.Instances[0].Sessions[1].VPNIP = unauthenticated, ""
		}
		json.NewEncoder(w).Encode(r)
	}))
	defer agent.Close()
	agents, _ := parseAgents("a=" + agent.URL)
	p := &poller{servers: agents, client: agent.Client(), store: s, geo: newGeo("", "")}
	p.poll()
	w := httptest.NewRecorder()
	p.serve(w, as(httptest.NewRequest("GET", "/api/sessions", nil), account{Role: roleAdmin}))
	if !strings.Contains(w.Body.String(), `"cn":"UNDEF"`) {
		t.Errorf("live hides the handshake in progress: %s", w.Body)
	}
	cns := map[string]record{}
	for _, x := range list(t, s, filter{scope: everything, from: at(-60), to: time.Now().Add(time.Hour), limit: 100}) {
		cns[x.CN] = x
	}
	if u1, ok := cns["u1"]; !ok || u1.VPNIP != "10.8.0.2" || len(cns) != 2 { // u1, and the old scanner until the next prune
		t.Errorf("sessions: %+v", cns)
	}
	var cn string
	s.db.QueryRow("SELECT cn FROM flows").Scan(&cn)
	if cn != "u1" {
		t.Errorf("access row user = %q", cn)
	}

	// prune moves the old scanner over; the API lists both attempts
	s.prune(time.Now())
	var n int
	s.db.QueryRow("SELECT count(*) FROM sessions WHERE cn = 'UNDEF'").Scan(&n)
	mux := http.NewServeMux()
	(&api{store: s}).routes(mux)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, as(httptest.NewRequest("GET", "/api/probes?from="+at(-60).Format(time.RFC3339), nil), account{Role: roleAdmin}))
	var got struct {
		Probes  []probe
		Summary probeSummary
	}
	json.Unmarshal(w.Body.Bytes(), &got)
	if n != 0 || len(got.Probes) != 2 || got.Summary.IPs != 2 || len(got.Summary.Countries) != 2 {
		t.Fatalf("UNDEF sessions %d; probes %s", n, w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, as(httptest.NewRequest("GET", "/api/probes.csv?q=198.51", nil), account{Role: roleAdmin}))
	if body := w.Body.String(); !strings.Contains(body, ",198.51.100.9,0,US,a,all-dev,udp,,,\r\n") || strings.Count(body, "\n") != 2 {
		t.Errorf("csv: %q", body)
	}

	// cid 2 finishes its handshake: it was a user, not a probe
	scanning = false
	p.poll()
	s.db.QueryRow("SELECT count(*) FROM probes").Scan(&n)
	if n != 1 {
		t.Errorf("probes after cid 2 authenticated: %d", n)
	}
}

// The connect history names what was stored as UNDEF: a probe that was in fact a user
// logging in goes back to sessions, an UNDEF session gets its name; the rest stay.
func TestLoginsNameUndef(t *testing.T) {
	s := open(t, t.TempDir(), 90*24*time.Hour, 0)
	t0 := at(0).Unix()
	ins := func(q string, args ...any) {
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// a user filed as a probe (dash 0.1.9 moving 0.1.8 data), a real scan, an UNDEF session
	ins("INSERT INTO probes (server, instance, cid, started, ended, profile, proto, real_ip, real_port, country) VALUES ('a', 'a/openvpn-tcp-sale-v2', 7, ?, ?, 'sale', 'tcp', '198.51.100.86', 60769, 'VN')", t0, t0+24)
	ins("INSERT INTO probes (server, instance, cid, started, ended, profile, proto, real_ip, real_port, country) VALUES ('a', 'a/openvpn-tcp-sale-v2', 8, ?, ?, 'sale', 'tcp', '192.0.2.66', 40000, 'NL')", t0, t0+10)
	tx, _ := s.db.Begin()
	st, _ := tx.Prepare(upsertSQL)
	upsert(st, record{Server: "a", CN: unauthenticated, Profile: "sale", Proto: "udp", Instance: "a/openvpn-udp-sale-v2", CID: 9,
		RealIP: "198.51.100.50", RealPort: 5000, Start: at(1), End: at(30)})
	tx.Commit()

	var asked []string
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/logins":
			asked = append(asked, r.URL.Query().Get("since"))
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "logins": []agentLogin{
				{T: t0 + 1, Profile: "sale", Proto: "tcp", User: "sale-alice", IP: "198.51.100.86", Port: 60769, VPNIP: "10.8.13.27"},
				{T: at(1).Unix() + 2, Profile: "sale", Proto: "udp", User: "sale-bob", IP: "198.51.100.50", Port: 5000, VPNIP: "10.8.12.96"},
				{T: t0, Profile: "sale", Proto: "tcp", User: "other", IP: "192.0.2.66", Port: 40001}, // another port: not the scan
			}})
		case "/api/v1/flows":
			json.NewEncoder(w).Encode(map[string]any{"enabled": false})
		default:
			json.NewEncoder(w).Encode(resp(true))
		}
	}))
	defer agent.Close()
	agents, _ := parseAgents("a=" + agent.URL)
	p := &poller{servers: agents, client: agent.Client(), store: s, geo: newGeo("", "")}
	p.poll()
	p.poll() // again: nothing doubled
	if len(asked) != 2 || asked[0] != "0" || asked[1] != fmt.Sprint(at(1).Unix()+2) || p.status()[0].Logins != "on" {
		t.Errorf("since %v, status %+v", asked, p.status())
	}
	got := map[string]record{}
	for _, x := range list(t, s, filter{scope: everything, from: at(-60), to: time.Now().Add(time.Hour), limit: 100}) {
		got[x.CN] = x
	}
	my, bob := got["sale-alice"], got["sale-bob"]
	if len(got) != 2 || my.VPNIP != "10.8.13.27" || my.RealPort != 60769 || my.Country != "VN" || !my.End.Equal(time.Unix(t0+24, 0).UTC()) ||
		bob.VPNIP != "10.8.12.96" {
		t.Errorf("sessions: %+v", got)
	}
	var probes []string
	rows, _ := s.db.Query("SELECT real_ip FROM probes")
	for rows.Next() {
		var ip string
		rows.Scan(&ip)
		probes = append(probes, ip)
	}
	rows.Close()
	if len(probes) != 1 || probes[0] != "192.0.2.66" {
		t.Errorf("probes left: %v", probes)
	}
}

// /metrics counts what the page shows: attempts that never authenticated, logins, access-log connections.
func TestMetricsCounters(t *testing.T) {
	min := time.Now().Truncate(time.Minute).Add(-2 * time.Minute).Unix()
	step := 0
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/flows":
			fl := []agentFlow{}
			if r.URL.Query().Get("since") == "0" {
				fl = []agentFlow{{T: min, Src: "10.8.0.2", Dst: "192.0.2.10", Port: 445, Proto: "tcp", First: min, Last: min, N: 5},
					{T: min, Src: "10.8.0.2", Dst: "10.8.0.1", Port: 53, Proto: "udp", First: min, Last: min, N: 2}} // the server itself
			}
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "skip": []string{"10.8.0.1"}, "flows": fl})
		case "/api/v1/failures":
			f := []agentFailure{{T: 100, Start: 40, End: 100, Instance: "openvpn-udp-all-dev-v2", Profile: "all-dev", Proto: "udp", IP: "192.0.2.9", Port: 1, Kind: "timeout"}} // before: not counted
			if step > 0 {
				f = append(f, agentFailure{T: 105, Start: 104, End: 104, Instance: "openvpn-udp-all-dev-v2", Profile: "all-dev", Proto: "udp", IP: "192.0.2.9", Port: 2, Kind: "not-openvpn"})
			}
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "failures": f})
		case "/api/v1/logins":
			l := []agentLogin{{T: 100, Profile: "all-dev", User: "u1"}} // first answer: history, not counted
			if step > 0 {
				l = append(l, agentLogin{T: 160, Profile: "all-dev", User: "u2"})
			}
			json.NewEncoder(w).Encode(map[string]any{"enabled": true, "logins": l})
		default:
			r := resp(true, 1, 2, 3)
			r.Instances[0].Sessions[1].CN = unauthenticated // cid 2: a user mid-handshake
			r.Instances[0].Sessions[2].CN = unauthenticated // cid 3: a scan
			if step > 0 {
				r = resp(true, 1, 2) // cid 2 authenticated, cid 3 gone
			}
			json.NewEncoder(w).Encode(r)
		}
	}))
	defer agent.Close()
	st := open(t, t.TempDir(), 90*24*time.Hour, 0)
	agents, _ := parseAgents("a=" + agent.URL)
	p := &poller{servers: agents, client: agent.Client(), store: st, geo: newGeo("", "")}
	p.poll()
	if m := metrics(p.status(), st.status()); !strings.Contains(m, `ovpn_dash_instance_unauthenticated{server="a",instance="openvpn-udp-all-dev-v2",profile="all-dev"} 2`) {
		t.Fatalf("first poll:\n%s", m)
	}
	step = 1
	p.poll()
	m := metrics(p.status(), st.status())
	for _, want := range []string{
		`ovpn_dash_unauthenticated_total{server="a",profile="all-dev",kind="not-openvpn"} 1`,
		`ovpn_dash_failures_up{server="a"} 1`,
		`ovpn_dash_logins_total{server="a",profile="all-dev"} 1`,
		`ovpn_dash_access_connections_total{server="a"} 5`,
		`ovpn_dash_instance_clients{server="a",instance="openvpn-udp-all-dev-v2",profile="all-dev"} 2`,
		`ovpn_dash_instance_unauthenticated{server="a",instance="openvpn-udp-all-dev-v2",profile="all-dev"} 0`,
		`ovpn_dash_instance_up{server="a",instance="openvpn-udp-all-dev-v2",profile="all-dev"} 1`,
		`ovpn_dash_access_log_up{server="a"} 1`,
		`ovpn_dash_connect_history_up{server="a"} 1`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(m, `kind="timeout"`) {
		t.Error("the first answer counted")
	}
	if t.Failed() {
		t.Log(m)
	}
}

// What OpenVPN's log says goes onto the probe a poll saw; an attempt no poll saw is added;
// a weaker report never replaces a stronger one; the same report twice changes nothing.
func TestApplyFailures(t *testing.T) {
	s := open(t, t.TempDir(), 90*24*time.Hour, 0)
	t0 := at(0).Unix()
	if _, err := s.db.Exec(`INSERT INTO probes (server, instance, cid, started, ended, profile, proto, real_ip, real_port, country)
		VALUES ('a', 'a/openvpn-tcp-sale-v2', 7, ?, ?, 'sale', 'tcp', '198.51.100.41', 2250, 'VN')`, t0, t0+55); err != nil {
		t.Fatal(err)
	}
	f := []agentFailure{
		{T: t0 + 61, Start: t0, End: t0 + 60, Instance: "openvpn-tcp-sale-v2", Profile: "sale", Proto: "tcp", IP: "198.51.100.41", Port: 2250,
			Kind: "stalled", Reason: "TLS key negotiation failed to occur within 60 seconds"},
		{T: t0 + 61, Start: t0 + 5, End: t0 + 5, Instance: "openvpn-tcp-sale-v2", Profile: "sale", Proto: "tcp", IP: "192.0.2.66", Port: 40000,
			Kind: "not-openvpn", Reason: "WARNING: Bad encapsulated packet length from peer"},
		{T: t0 + 61, Start: t0 + 6, End: t0 + 6, Instance: "openvpn-tcp-sale-v2", Profile: "sale", Proto: "tcp", IP: "192.0.2.70", Port: 1194,
			Kind: "cert", CN: "sale-bob", Reason: "certificate has expired"},
	}
	cc := func(ip string) string { return map[string]string{"192.0.2.66": "NL"}[ip] }
	for range 2 {
		if err := s.applyFailures("a", f, cc); err != nil {
			t.Fatal(err)
		}
	}
	weaker := f[0]
	weaker.Kind = "reset"
	if err := s.applyFailures("a", []agentFailure{weaker}, cc); err != nil {
		t.Fatal(err)
	}
	got := map[string]probe{}
	if err := s.eachProbe(context.Background(), filter{scope: everything, from: at(-1), to: at(5), limit: 10}, func(p probe) error { got[p.RealIP] = p; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("probes: %+v", got)
	}
	if p := got["198.51.100.41"]; p.Kind != "stalled" || p.Country != "VN" || p.End.Unix() != t0+60 {
		t.Errorf("seen by a poll: %+v", p)
	}
	if p := got["192.0.2.66"]; p.Kind != "not-openvpn" || p.Country != "NL" || p.Start.Unix() != t0+5 {
		t.Errorf("log only: %+v", p)
	}
	if p := got["192.0.2.70"]; p.Kind != "cert" || p.CN != "sale-bob" || p.Reason != "certificate has expired" {
		t.Errorf("certificate: %+v", p)
	}
	sum, err := s.probeSummary(context.Background(), filter{scope: everything, from: at(-1), to: at(5), kind: "cert"})
	if err != nil || sum.Attempts != 1 {
		t.Errorf("kind filter: %+v %v", sum, err)
	}
	if sum, _ := s.probeSummary(context.Background(), filter{scope: everything, from: at(-1), to: at(5)}); sum.Kinds["stalled"] != 1 || sum.Kinds["not-openvpn"] != 1 {
		t.Errorf("kinds: %+v", sum.Kinds)
	}
}

// A user with many sessions in the last hour is listed; one with a few, or with old ones, is not.
func TestUnstableUsers(t *testing.T) {
	s := open(t, t.TempDir(), 90*24*time.Hour, 0)
	now := time.Now().Truncate(time.Second)
	tx, _ := s.db.Begin()
	st, _ := tx.Prepare(upsertSQL)
	add := func(cn string, cid uint64, ago time.Duration) {
		start := now.Add(-ago)
		if err := upsert(st, record{Server: "a", CN: cn, Profile: "sale", Proto: "udp", Instance: "a/openvpn-udp-sale-v2", CID: cid,
			RealIP: "198.51.100.5", RealPort: int(cid), Start: start, End: start.Add(20 * time.Second), BytesRx: 10}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 6 {
		add("sale-alice", uint64(i+1), time.Duration(i+1)*5*time.Minute)
	}
	add("sale-bob", 20, 10*time.Minute)
	add("sale-bob", 21, 20*time.Minute)
	for i := range 6 {
		add("sale-carol", uint64(30+i), 3*time.Hour+time.Duration(i)*time.Minute)
	}
	for i, prof := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} { // one session per profile (an OpenVPN restart)
		if err := upsert(st, record{Server: "a", CN: "ops", Profile: prof, Proto: "udp", Instance: "a/openvpn-udp-" + prof + "-v2", CID: uint64(50 + i),
			RealIP: "198.51.100.6", Start: now.Add(-5 * time.Minute), End: now}); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	got, err := s.unstableUsers(context.Background(), now.Add(-time.Hour), 5, "", everything)
	if err != nil || len(got) != 1 || got[0].CN != "sale-alice" || got[0].Sessions != 6 || got[0].AvgSecs != 20 || got[0].IPs != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ := s.unstableUsers(context.Background(), now.Add(-time.Hour), 5, "b", everything); len(got) != 0 {
		t.Errorf("server b: %+v", got)
	}
}
