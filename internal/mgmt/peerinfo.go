package mgmt

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Device is what the client reported about itself (IV_* peer info) when it
// connected. Self-reported, not verified: good for "who uses what", not for security.
type Device struct {
	Plat    string `json:"plat,omitempty"`     // IV_PLAT: win, mac, linux, ios, android, ...
	PlatVer string `json:"plat_ver,omitempty"` // IV_PLAT_VER (only with push-peer-info or OpenVPN Connect)
	GUI     string `json:"gui,omitempty"`      // IV_GUI_VER: the app, e.g. OpenVPN_GUI_11, net.openvpn.connect.android_3.4
	Ver     string `json:"ver,omitempty"`      // IV_VER: OpenVPN core version
	HWAddr  string `json:"hwaddr,omitempty"`   // IV_HWADDR (only with push-peer-info)
}

// LogLine is one line of OpenVPN's log cache ("log all"): unix time and message.
type LogLine struct {
	T   int64
	Msg string
}

// ReadLog reads "log all" output until END.
func ReadLog(r io.Reader) ([]LogLine, error) {
	var out []LogLine
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "")
		if line == "END" {
			return out, nil
		}
		if strings.HasPrefix(line, "ERROR:") {
			return nil, fmt.Errorf("management: %s", strings.TrimSpace(line[len("ERROR:"):]))
		}
		// "1795746178,I,1.2.3.4:51234 peer info: IV_PLAT=win"
		ts, rest, ok := strings.Cut(line, ",")
		t, err := strconv.ParseInt(ts, 10, 64)
		if !ok || err != nil {
			continue // the >INFO banner
		}
		_, msg, _ := strings.Cut(rest, ",")
		out = append(out, LogLine{T: t, Msg: msg})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, ErrNoEnd
}

// ReadPeerInfo is ReadLog, then PeerInfo.
func ReadPeerInfo(r io.Reader) (map[string]Device, error) {
	lines, err := ReadLog(r)
	if err != nil {
		return nil, err
	}
	return PeerInfo(lines), nil
}

// PeerInfo returns the device each address reported, keyed by AddrKey. A later
// handshake of the same address wins.
//
// The cache drops its oldest lines first, and the agent's own polls fill it fast
// (~250 lines = ~4 min), so the oldest block is often cut at the top: lines of an
// address count only after its IV_VER (the first line of every handshake).
func PeerInfo(lines []LogLine) map[string]Device {
	out := map[string]Device{}
	for _, l := range lines {
		addr, kv, ok := strings.Cut(l.Msg, " peer info: ")
		if !ok {
			continue
		}
		if i := strings.LastIndex(addr, "/"); i >= 0 { // "cn/addr" once the client is authenticated
			addr = addr[i+1:]
		}
		k, v, _ := strings.Cut(kv, "=")
		key := AddrKey(SplitAddr(addr))
		d, started := out[key]
		if !started && k != "IV_VER" {
			continue // the start of this block already left the cache
		}
		switch k {
		case "IV_VER": // first line of every handshake: start over
			d = Device{Ver: v}
		case "IV_PLAT":
			d.Plat = v
		case "IV_PLAT_VER":
			d.PlatVer = v
		case "IV_GUI_VER":
			d.GUI = v
		case "IV_HWADDR":
			d.HWAddr = v
		default:
			continue
		}
		out[key] = d
	}
	return out
}

// AddrKey identifies a client by real IP and port, the same way in "status 3" and the log.
func AddrKey(ip string, port int) string { return ip + "|" + strconv.Itoa(port) }
