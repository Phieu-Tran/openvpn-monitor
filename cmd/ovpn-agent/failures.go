package main

import (
	"cmp"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ovpn-dash/internal/mgmt"
)

// Connections to OpenVPN that never authenticate, told apart by OpenVPN's own log lines
// (the "log all" cache read on every poll anyway). Before a client is authenticated OpenVPN
// prefixes its lines with "ip:port", after with "cn/ip:port"; lines about other things may
// carry the prefix too (MANAGEMENT: ...), so only the message decides.
//
// Kinds, weakest first; an attempt keeps the strongest line seen:
const (
	kindReset      = "reset"       // closed before the TLS handshake ended, nothing else known
	kindTimeout    = "timeout"     // TLS not done within hand-window, no certificate seen
	kindTLSCrypt   = "tls-crypt"   // packets not sealed with the server's tls-crypt key
	kindNotOpenVPN = "not-openvpn" // not OpenVPN at all (HTTP, TLS, ... on the port): a scan
	kindStalled    = "stalled"     // sent a certificate the CA signed, TLS still not done
	kindCert       = "cert"        // certificate rejected (expired, revoked, ...)
)

var kindRank = map[string]int{kindReset: 1, kindTimeout: 2, kindTLSCrypt: 3, kindNotOpenVPN: 3, kindStalled: 4, kindCert: 5}

const (
	failQuiet   = 90 * time.Second // an attempt with a kind and no line for this long is over
	failForget  = 10 * time.Minute // one without a kind (e.g. a user whose login left the cache)
	failOpenMax = 10000            // attempts followed per instance (a flood of spoofed UDP sources)
	failKeep    = 24 * time.Hour
)

type failure struct {
	T        int64  `json:"t"`     // when the agent reported it: the dash's cursor
	Start    int64  `json:"start"` // first log line (TCP: the connection), unix seconds
	End      int64  `json:"end"`   // last log line
	Instance string `json:"instance"`
	Profile  string `json:"profile"`
	Proto    string `json:"proto"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Kind     string `json:"kind"`
	CN       string `json:"cn,omitempty"`     // the certificate's, when OpenVPN read one
	Reason   string `json:"reason,omitempty"` // OpenVPN's words
}

type attempt struct {
	start, seen  int64
	kind, reason string
	cn           string
	verified     bool // a certificate signed by the CA was presented
}

// failTracker follows one instance's log cache from poll to poll.
type failTracker struct {
	lastT    int64
	lastMsgs map[string]bool // messages at lastT already read: the cache is read whole every time
	open     map[string]*attempt
}

var (
	afAddr = regexp.MustCompile(`\[AF_INET6?\](\S+)`)
	within = regexp.MustCompile(`within (\d+) seconds`)
	certCN = regexp.MustCompile(`CN=([^,]+)`)
)

// process reads the lines not seen yet and returns the attempts that are over.
func (ft *failTracker) process(lines []mgmt.LogLine, now time.Time) []ended {
	if ft.open == nil {
		ft.open = map[string]*attempt{}
	}
	var out []ended
	emit := func(addr string, a *attempt) {
		out = append(out, ended{addr, *a})
		delete(ft.open, addr)
	}
	lastT, lastMsgs := ft.lastT, ft.lastMsgs
	for _, l := range lines {
		if l.T < ft.lastT || l.T == ft.lastT && ft.lastMsgs[l.Msg] {
			continue
		}
		if l.T > lastT {
			lastT, lastMsgs = l.T, map[string]bool{}
		}
		if l.T == lastT {
			if lastMsgs == nil {
				lastMsgs = map[string]bool{}
			}
			lastMsgs[l.Msg] = true
		}
		ft.line(l, emit)
	}
	ft.lastT, ft.lastMsgs = lastT, lastMsgs
	for addr, a := range ft.open {
		switch quiet := now.Sub(time.Unix(a.seen, 0)); {
		case a.kind != "" && quiet > failQuiet:
			emit(addr, a)
		case a.kind == "" && quiet > failForget:
			delete(ft.open, addr)
		}
	}
	return out
}

// ended is an attempt that is over, with its address.
type ended struct {
	addr string
	attempt
}

func (ft *failTracker) get(addr string, t int64) *attempt {
	a := ft.open[addr]
	if a == nil {
		if len(ft.open) >= failOpenMax {
			return nil // ponytail: drops new sources under a flood; a counter if that ever matters
		}
		a = &attempt{start: t}
		ft.open[addr] = a
	}
	a.seen = t
	return a
}

func (a *attempt) raise(kind, reason string) {
	if kindRank[kind] > kindRank[a.kind] {
		a.kind, a.reason = kind, reason
	}
}

func (ft *failTracker) line(l mgmt.LogLine, emit func(string, *attempt)) {
	msg := l.Msg
	// Lines about a source without a client instance (yet): "... from [AF_INET]1.2.3.4:5".
	if m := afAddr.FindStringSubmatch(msg); m != nil {
		var kind string
		switch {
		case strings.HasPrefix(msg, "TCP connection established with "):
		case strings.Contains(msg, "tls-crypt unwrapping failed"):
			kind = kindTLSCrypt
		case strings.Contains(msg, "unknown opcode received"), strings.Contains(msg, "Non-OpenVPN client protocol"):
			kind = kindNotOpenVPN
		default:
			return
		}
		if a := ft.get(m[1], l.T); a != nil && kind != "" {
			a.raise(kind, reasonOf(msg))
		}
		return
	}
	addr, rest, ok := strings.Cut(msg, " ")
	if !ok {
		return
	}
	if i := strings.LastIndexByte(addr, '/'); i >= 0 { // authenticated: not a failure
		delete(ft.open, addr[i+1:])
		return
	}
	if ip, _ := mgmt.SplitAddr(addr); !validIP(ip) {
		return
	}
	var kind string
	switch {
	case strings.HasPrefix(rest, "VERIFY OK"):
		if a := ft.get(addr, l.T); a != nil {
			a.verified = true
			if m := certCN.FindStringSubmatch(rest); m != nil && strings.Contains(rest, "depth=0") {
				a.cn = m[1]
			}
		}
		return
	case strings.HasPrefix(rest, "VERIFY") && (strings.Contains(rest, "ERROR") || strings.HasPrefix(rest, "VERIFY CRL")):
		if a := ft.get(addr, l.T); a != nil {
			a.raise(kindCert, certReason(rest))
			if m := certCN.FindStringSubmatch(rest); m != nil {
				a.cn = m[1]
			}
		}
		return
	case strings.Contains(rest, "TLS key negotiation failed"):
		kind = kindTimeout
	case strings.Contains(rest, "Bad encapsulated packet length"), strings.Contains(rest, "Non-OpenVPN client protocol"),
		strings.Contains(rest, "unknown opcode received"):
		kind = kindNotOpenVPN
	case strings.Contains(rest, "tls-crypt unwrap"):
		kind = kindTLSCrypt
	case strings.Contains(rest, "Connection reset"):
		kind = kindReset
	case strings.Contains(rest, "] received, client-instance "): // SIGUSR1/SIGTERM: this attempt is over
		if a := ft.open[addr]; a != nil {
			a.seen = l.T
			if a.kind == "" && strings.Contains(rest, "connection-reset") {
				a.raise(kindReset, "connection reset")
			}
			if a.kind != "" {
				emit(addr, a)
			} else {
				delete(ft.open, addr)
			}
		}
		return
	default:
		return
	}
	a := ft.get(addr, l.T)
	if a == nil {
		return
	}
	if kind == kindTimeout {
		if a.verified {
			kind = kindStalled
		}
		if m := within.FindStringSubmatch(rest); m != nil { // started hand-window seconds before
			n, _ := strconv.ParseInt(m[1], 10, 64)
			a.start = min(a.start, l.T-n)
		}
	}
	a.raise(kind, reasonOf(rest))
}

func validIP(s string) bool { _, err := netip.ParseAddr(s); return err == nil }

// reasonOf keeps OpenVPN's words, without the address and the advice in parentheses.
func reasonOf(s string) string {
	s = strings.TrimPrefix(s, "TLS Error: ")
	s = afAddr.ReplaceAllString(s, "")
	if i := strings.Index(s, " ("); i > 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "from"))
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// certReason: "VERIFY ERROR: depth=0, error=certificate has expired: CN=x" -> "certificate has expired".
func certReason(s string) string {
	if _, e, ok := strings.Cut(s, "error="); ok {
		e, _, _ = strings.Cut(e, ":")
		return strings.TrimSpace(e)
	}
	return reasonOf(s)
}

// failLog keeps what the instances reported, for the dash.
type failLog struct {
	mu     sync.Mutex
	events []failure // by T
}

func (f *failLog) add(evs []failure, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, evs...)
	i, _ := slices.BinarySearchFunc(f.events, now.Add(-failKeep).Unix(), func(e failure, t int64) int { return cmp.Compare(e.T, t) })
	f.events = f.events[i:]
}

type failStatus struct {
	Enabled  bool      `json:"enabled"`
	Failures []failure `json:"failures"`
}

// since returns what was reported at or after since (the dash passes the last T it has:
// the same report may come twice, the dash's use of it is idempotent).
func (f *failLog) since(since int64) failStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	i, _ := slices.BinarySearchFunc(f.events, since, func(e failure, t int64) int { return cmp.Compare(e.T, t) })
	out := slices.Clone(f.events[i:min(len(f.events), i+loginMax)])
	if out == nil {
		out = []failure{}
	}
	return failStatus{Enabled: true, Failures: out}
}
