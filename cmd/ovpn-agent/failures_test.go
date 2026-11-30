package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"ovpn-dash/internal/mgmt"
)

// Lines as OpenVPN 2.6 writes them (verb 3), addresses and names made up.
func TestFailures(t *testing.T) {
	const t0 = 1795746000
	var lines []mgmt.LogLine
	add := func(dt int64, msg string) { lines = append(lines, mgmt.LogLine{T: t0 + dt, Msg: msg}) }
	// TCP, nothing but the connection, 60 s: not known who
	add(0, "TCP connection established with [AF_INET]198.51.100.41:2250")
	add(0, "198.51.100.41:2250 MANAGEMENT: CMD 'status 3'") // the prefix of whoever OpenVPN was busy with
	// a user: verified, then authenticated
	add(1, "TCP connection established with [AF_INET]203.0.113.86:59964")
	add(2, "203.0.113.86:59964 VERIFY OK: depth=1, CN=VPN-CA example")
	add(2, "203.0.113.86:59964 VERIFY KU OK")
	add(3, "sale-alice/203.0.113.86:59964 MULTI_sva: pool returned IPv4=10.8.13.27")
	add(9, "sale-alice/203.0.113.86:59964 Connection reset, restarting [0]")
	// a scan: HTTP on the TCP port
	add(4, "TCP connection established with [AF_INET]192.0.2.66:40000")
	add(4, "192.0.2.66:40000 WARNING: Bad encapsulated packet length from peer (18245), which must be > 0 and <= 1627 -- please ensure that --tun-mtu or --link-mtu is equal on both peers -- [Attempting restart...]")
	add(4, "192.0.2.66:40000 Connection reset, restarting [0]")
	add(4, "192.0.2.66:40000 SIGUSR1[soft,connection-reset] received, client-instance restarting")
	// an expired certificate
	add(5, "192.0.2.70:1194 VERIFY OK: depth=1, CN=VPN-CA example")
	add(5, "192.0.2.70:1194 VERIFY ERROR: depth=0, error=certificate has expired: CN=sale-bob, serial=12")
	add(5, "192.0.2.70:1194 TLS Error: TLS handshake failed")
	add(5, "192.0.2.70:1194 SIGUSR1[soft,tls-error] received, client-instance restarting")
	// a valid certificate, TLS still not done
	add(6, "192.0.2.71:5000 VERIFY OK: depth=1, CN=VPN-CA example")
	// UDP packets without the tls-crypt key: no client instance, no end line
	add(7, "tls-crypt unwrap error: packet authentication failed")
	add(7, "TLS Error: tls-crypt unwrapping failed from [AF_INET]192.0.2.90:5353")
	add(8, "TLS Error: tls-crypt unwrapping failed from [AF_INET]192.0.2.90:5353")
	// a TCP port check: open, close
	add(8, "TCP connection established with [AF_INET]192.0.2.80:777")
	add(8, "192.0.2.80:777 Connection reset, restarting [0]")
	add(8, "192.0.2.80:777 SIGUSR1[soft,connection-reset] received, client-instance restarting")
	add(60, "198.51.100.41:2250 TLS Error: TLS key negotiation failed to occur within 60 seconds (check your network connectivity)")
	add(60, "198.51.100.41:2250 TLS Error: TLS handshake failed")
	add(60, "198.51.100.41:2250 SIGUSR1[soft,tls-error] received, client-instance restarting")
	add(66, "192.0.2.71:5000 TLS Error: TLS key negotiation failed to occur within 60 seconds (check your network connectivity)")
	add(66, "192.0.2.71:5000 SIGUSR1[soft,tls-error] received, client-instance restarting")

	var ft failTracker
	got := map[string]ended{}
	collect := func(es []ended) {
		for _, e := range es {
			if _, dup := got[e.addr]; dup {
				t.Errorf("%s twice", e.addr)
			}
			got[e.addr] = e
		}
	}
	collect(ft.process(lines, time.Unix(t0+67, 0)))
	collect(ft.process(lines, time.Unix(t0+68, 0))) // the same cache again: nothing new
	if _, ok := got["192.0.2.90:5353"]; ok {
		t.Error("tls-crypt reported before it went quiet")
	}
	collect(ft.process(lines, time.Unix(t0+8+100, 0)))

	want := map[string]string{
		"198.51.100.41:2250": "timeout 0-60",
		"192.0.2.66:40000":   "not-openvpn 4-4",
		"192.0.2.70:1194":    "cert 5-5 sale-bob certificate has expired",
		"192.0.2.71:5000":    "stalled 6-66",
		"192.0.2.90:5353":    "tls-crypt 7-8",
		"192.0.2.80:777":     "reset 8-8",
	}
	if len(got) != len(want) {
		t.Errorf("got %d: %+v", len(got), got)
	}
	for addr, w := range want {
		e, ok := got[addr]
		s := strings.TrimSpace(strings.Join([]string{e.kind, itoa(e.start-t0) + "-" + itoa(e.seen-t0), e.cn}, " "))
		if e.kind == kindCert {
			s += " " + e.reason
		}
		if !ok || s != w {
			t.Errorf("%s: %q, want %q (%+v)", addr, s, w, e)
		}
	}
	if r := got["198.51.100.41:2250"].reason; r != "TLS key negotiation failed to occur within 60 seconds" {
		t.Errorf("reason %q", r)
	}
	if len(ft.open) != 0 {
		t.Errorf("still open: %v", ft.open)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
