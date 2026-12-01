package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Login. data/users holds one "name:salt:hash" line per user (PBKDF2-SHA256), written by
// `ovpn-dash -passwd <name>`. Login is always required: with no user (no file, empty file)
// nobody gets in. The page and /healthz, /metrics stay open; /api/* needs a session.

const (
	pbkdfIter  = 600_000
	sessionTTL = 7 * 24 * time.Hour
	cookieName = "ovpn_session"
)

type auth struct {
	file   string
	record func(user, ip string, ok bool) // keeps each attempt (store); nil = log only
	key    []byte                         // signs session cookies; ponytail: new on every start, so a restart logs everyone out
	mu     sync.Mutex                     // ponytail: one login attempt at a time + 1s per failure = brute force throttle for all clients
}

func newAuth(file string) *auth {
	return &auth{file: file, key: []byte(rand.Text())}
}

// hasUsers tells the login page to explain how to add the first user.
func (a *auth) hasUsers() bool {
	b, _ := os.ReadFile(a.file)
	return strings.Contains(string(b), ":")
}

func hashPassword(pw string, salt []byte) string {
	k, err := pbkdf2.Key(sha256.New, pw, salt, pbkdfIter, 32)
	if err != nil {
		return ""
	}
	return base64.RawStdEncoding.EncodeToString(k)
}

// lookup returns the stored "salt:hash" of name, "" if there is none. The file is read every
// time, so adding, changing or removing a user needs no restart.
func (a *auth) lookup(name string) string {
	b, _ := os.ReadFile(a.file)
	for line := range strings.Lines(string(b)) {
		n, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok && name != "" && n == name {
			return rest
		}
	}
	return ""
}

// verify returns the stored entry of name when pw matches it, else "".
func (a *auth) verify(name, pw string) string {
	stored := a.lookup(name)
	salt64, want, _ := strings.Cut(stored, ":")
	salt, _ := base64.RawStdEncoding.DecodeString(salt64)
	got := hashPassword(pw, salt) // also for unknown names, so the time taken does not tell which exist
	if stored == "" || got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return ""
	}
	return stored
}

// sign covers the stored hash too: a new password or a removed user ends their sessions.
func (a *auth) sign(name string, exp int64, stored string) string {
	m := hmac.New(sha256.New, a.key)
	fmt.Fprintf(m, "%s\n%d\n%s", name, exp, stored)
	return hex.EncodeToString(m.Sum(nil))
}

// user returns who the request's session cookie belongs to, "" if none or not valid.
func (a *auth) user(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 {
		return ""
	}
	nb, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	name := string(nb)
	if err1 != nil || err2 != nil || time.Now().Unix() > exp {
		return ""
	}
	stored := a.lookup(name)
	if stored == "" || !hmac.Equal([]byte(parts[2]), []byte(a.sign(name, exp, stored))) {
		return ""
	}
	return name
}

func (a *auth) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"user": a.user(r), "users": a.hasUsers()})
	})
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r)})
		writeJSON(w, map[string]string{})
	})
}

// wrap answers 401 to /api/* without a valid session, except login and me.
func (a *auth) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") && p != "/api/login" && p != "/api/me" && a.user(r) == "" {
			jsonError(w, http.StatusUnauthorized, "login required")
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ User, Password string }
	// JSON only: a form on another site cannot send it without a CORS preflight.
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		jsonError(w, http.StatusBadRequest, "bad request")
		return
	}
	from := r.Header.Get("X-Real-IP")
	if from == "" {
		from, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	stored := a.verify(in.User, in.Password)
	if stored == "" {
		time.Sleep(time.Second)
		log.Printf("login: failed for %q from %s", in.User, from)
		a.note(in.User, from, false)
		jsonError(w, http.StatusUnauthorized, "wrong user or password")
		return
	}
	exp := time.Now().Add(sessionTTL).Unix()
	val := base64.RawURLEncoding.EncodeToString([]byte(in.User)) + "." + strconv.FormatInt(exp, 10) + "." + a.sign(in.User, exp, stored)
	// No Path: it defaults to this request's folder (/api, or /<prefix>/api behind Nginx),
	// the only place the cookie is needed.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: val, Expires: time.Unix(exp, 0), HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r)})
	log.Printf("login: %s from %s", in.User, from)
	a.note(in.User, from, true)
	writeJSON(w, map[string]string{"user": in.User})
}

func (a *auth) note(user, ip string, ok bool) {
	if a.record != nil {
		a.record(user, ip, ok)
	}
}

// isHTTPS: Nginx terminates TLS, so it has to say so (proxy_set_header X-Forwarded-Proto $scheme).
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// setPassword adds name to the users file or changes its password; an empty password removes it.
// ponytail: the password is read as a plain line, so a terminal shows it while typed.
func setPassword(file, name string, in io.Reader) error {
	if name == "" || strings.ContainsAny(name, ": \t\r\n") {
		return errors.New("user name: not empty, no ':' or spaces")
	}
	fmt.Fprint(os.Stderr, "Password for "+name+" (empty = remove the user): ")
	pw, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && pw == "" && !errors.Is(err, io.EOF) {
		return err
	}
	pw = strings.TrimRight(pw, "\r\n")
	if pw != "" && len(pw) < 8 {
		return errors.New("password: at least 8 characters")
	}
	old, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var out strings.Builder
	for line := range strings.Lines(string(old)) {
		if n, _, _ := strings.Cut(strings.TrimSpace(line), ":"); n != name && strings.TrimSpace(line) != "" {
			out.WriteString(strings.TrimRight(line, "\r\n") + "\n")
		}
	}
	if pw != "" {
		salt := make([]byte, 16)
		rand.Read(salt)
		out.WriteString(name + ":" + base64.RawStdEncoding.EncodeToString(salt) + ":" + hashPassword(pw, salt) + "\n")
	}
	return os.WriteFile(file, []byte(out.String()), 0o600)
}
