package main

import (
	"bufio"
	"context"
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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ovpn-dash/internal/app"
)

// Login. data/users holds one line per login (PBKDF2-SHA256):
//
//	name:salt:hash                          an admin: sees everything, manages logins and settings
//	name:salt:hash:["server/profile",...]   a user: sees only these clusters ([] = none)
//
// `ovpn-dash -passwd <name>` writes admins (the first one has to come from there); admins add
// the rest on the Accounts page. Login is always required: with no login (no file, empty
// file) nobody gets in. The page and /healthz stay open; /api/* needs a session, /api/admin/*
// an admin and /metrics the bearer token in data/metrics.token (see bearer).

const (
	pbkdfIter  = 600_000
	sessionTTL = 7 * 24 * time.Hour
	cookieName = "ovpn_session"
	roleAdmin  = "admin"
	roleUser   = "user"
)

// account is one login. The zero value is nobody: no role, sees nothing.
type account struct {
	Name       string   `json:"name"`
	Role       string   `json:"role"`
	Allow      []string `json:"allow"` // a user's clusters, "server/profile"; an admin sees all
	salt, hash string
}

func (u account) admin() bool { return u.Role == roleAdmin }

func (u account) scope() scope {
	if u.admin() {
		return everything
	}
	return scope{allow: u.Allow}
}

func hashPassword(pw string, salt []byte) string {
	k, err := pbkdf2.Key(sha256.New, pw, salt, pbkdfIter, 32)
	if err != nil {
		return ""
	}
	return base64.RawStdEncoding.EncodeToString(k)
}

// check reports whether pw is the account's password. It hashes for nobody (an unknown
// name) too, so the time taken does not tell which names exist.
func (u account) check(pw string) bool {
	salt, _ := base64.RawStdEncoding.DecodeString(u.salt)
	got := hashPassword(pw, salt)
	return u.hash != "" && got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(u.hash)) == 1
}

func (u *account) setPassword(pw string) error {
	if len(pw) < 8 {
		return errors.New("password: at least 8 characters")
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	u.salt, u.hash = base64.RawStdEncoding.EncodeToString(salt), hashPassword(pw, salt)
	return nil
}

func validName(name string) error {
	if name == "" || len(name) > 64 || strings.ContainsAny(name, ": \t\r\n") {
		return errors.New("user name: 1 to 64 characters, no ':' or spaces")
	}
	return nil
}

// readUsers reads the users file; no file = no users.
func readUsers(file string) ([]account, error) {
	b, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var out []account
	for line := range strings.Lines(string(b)) {
		p := strings.SplitN(strings.TrimSpace(line), ":", 4)
		if len(p) < 3 || p[0] == "" {
			continue
		}
		u := account{Name: p[0], salt: p[1], hash: p[2], Role: roleAdmin}
		if len(p) == 4 {
			u.Role, u.Allow = roleUser, []string{}
			if json.Unmarshal([]byte(p[3]), &u.Allow) != nil {
				u.Allow = []string{} // not readable: sees nothing
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// writeUsers replaces the users file in one step, so a reader never sees half of it.
func writeUsers(file string, users []account) error {
	var out strings.Builder
	for _, u := range users {
		out.WriteString(u.Name + ":" + u.salt + ":" + u.hash)
		if !u.admin() {
			allow, _ := json.Marshal(append([]string{}, u.Allow...)) // one line: JSON escapes line breaks
			out.WriteString(":" + string(allow))
		}
		out.WriteString("\n")
	}
	tmp := file + ".new"
	if err := os.WriteFile(tmp, []byte(out.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

type auth struct {
	file   string
	record func(user, ip string, ok bool) // keeps each attempt (store); nil = log only
	key    []byte                         // signs session cookies; ponytail: new on every start, so a restart logs everyone out
	mu     sync.Mutex                     // ponytail: one password check at a time + 1s per failure = brute force throttle for all clients
	fmu    sync.Mutex                     // one writer of the users file; taken after mu, never before
}

func newAuth(file string) *auth {
	return &auth{file: file, key: []byte(rand.Text())}
}

// hasUsers tells the login page to explain how to add the first user.
func (a *auth) hasUsers() bool {
	users, _ := readUsers(a.file)
	return len(users) > 0
}

// find returns the login called name. The file is read every time, so a change (here or by
// -passwd) needs no restart.
func (a *auth) find(name string) (account, bool) {
	users, _ := readUsers(a.file)
	i := slices.IndexFunc(users, func(u account) bool { return u.Name == name })
	if i < 0 {
		return account{}, false
	}
	return users[i], true
}

// change rewrites the users file with what fn makes of it.
func (a *auth) change(fn func([]account) ([]account, error)) error {
	a.fmu.Lock()
	defer a.fmu.Unlock()
	users, err := readUsers(a.file)
	if err != nil {
		return err
	}
	if users, err = fn(users); err != nil {
		return err
	}
	return writeUsers(a.file, users)
}

// sign covers the stored password hash: a new password or a removed login ends its sessions.
// Role and clusters are read on every request, so changing those needs no new login.
func (a *auth) sign(u account, exp int64) string {
	m := hmac.New(sha256.New, a.key)
	fmt.Fprintf(m, "%s\n%d\n%s:%s", u.Name, exp, u.salt, u.hash)
	return hex.EncodeToString(m.Sum(nil))
}

// user returns who the request's session cookie belongs to; false if none or not valid.
func (a *auth) user(r *http.Request) (account, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return account{}, false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 {
		return account{}, false
	}
	nb, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || time.Now().Unix() > exp {
		return account{}, false
	}
	u, ok := a.find(string(nb))
	if !ok || !hmac.Equal([]byte(parts[2]), []byte(a.sign(u, exp))) {
		return account{}, false
	}
	return u, true
}

// startSession sets the session cookie of u.
func (a *auth) startSession(w http.ResponseWriter, r *http.Request, u account) {
	exp := time.Now().Add(sessionTTL).Unix()
	val := base64.RawURLEncoding.EncodeToString([]byte(u.Name)) + "." + strconv.FormatInt(exp, 10) + "." + a.sign(u, exp)
	// No Path: it defaults to this request's folder (/api, or /<prefix>/api behind Nginx),
	// the only place the cookie is needed.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: val, Expires: time.Unix(exp, 0), HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r)})
}

type whoKey struct{}

// as marks r as made by u; who reads it back. Without a login who is nobody, who sees nothing.
func as(r *http.Request, u account) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), whoKey{}, u))
}

func who(r *http.Request) account {
	u, _ := r.Context().Value(whoKey{}).(account)
	return u
}

func (a *auth) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		u, _ := a.user(r)
		writeJSON(w, map[string]any{"user": u.Name, "role": u.Role, "allow": u.Allow, "users": a.hasUsers()})
	})
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r)})
		writeJSON(w, map[string]string{})
	})
	mux.HandleFunc("POST /api/password", a.password)
	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		users, err := readUsers(a.file)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]any{"users": users})
	})
	mux.HandleFunc("POST /api/admin/users", a.saveUser)
}

// wrap answers 401 to /api/* without a valid session (except login and me) and 403 to
// /api/admin/* for a login that is not an admin. Handlers read the login with who.
func (a *auth) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") && p != "/api/login" && p != "/api/me" {
			u, ok := a.user(r)
			if !ok {
				jsonError(w, http.StatusUnauthorized, "login required")
				return
			}
			if strings.HasPrefix(p, "/api/admin/") && !u.admin() {
				jsonError(w, http.StatusForbidden, "admins only")
				return
			}
			r = as(r, u)
		}
		h.ServeHTTP(w, r)
	})
}

// bearer lets through only requests with the token in file (Prometheus). The file is read
// every time, so a new token needs no restart; no file or a short token = nobody gets in.
func bearer(file string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := app.ReadToken(file)
		if err != nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

// readJSON decodes a small JSON body; false = answered 400. JSON only: a form on another
// site cannot send it without a CORS preflight.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v) != nil {
		jsonError(w, http.StatusBadRequest, "bad request")
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ User, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	from := clientIP(r)
	a.mu.Lock()
	defer a.mu.Unlock()
	u, _ := a.find(in.User)
	if !u.check(in.Password) {
		time.Sleep(time.Second)
		log.Printf("login: failed for %q from %s", in.User, from)
		a.note(in.User, from, false)
		jsonError(w, http.StatusUnauthorized, "wrong user or password")
		return
	}
	a.startSession(w, r, u)
	log.Printf("login: %s (%s) from %s", u.Name, u.Role, from)
	a.note(u.Name, from, true)
	writeJSON(w, map[string]string{"user": u.Name})
}

// password changes the password of the login that asks, given the current one.
func (a *auth) password(w http.ResponseWriter, r *http.Request) {
	var in struct{ Old, New string }
	if !readJSON(w, r, &in) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	u, _ := a.find(who(r).Name)
	if !u.check(in.Old) {
		time.Sleep(time.Second)
		jsonError(w, http.StatusBadRequest, "wrong current password")
		return
	}
	err := a.change(func(users []account) ([]account, error) {
		i := slices.IndexFunc(users, func(x account) bool { return x.Name == u.Name })
		if i < 0 {
			return nil, errors.New("no such user")
		}
		err := users[i].setPassword(in.New)
		u = users[i]
		return users, err
	})
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.startSession(w, r, u) // the old cookie was signed with the old hash
	log.Printf("users: %s changed their password, from %s", u.Name, clientIP(r))
	writeJSON(w, map[string]string{})
}

// saveUser (admins): add a login, change its role, clusters or password, or delete it.
// An empty password keeps the one a login has.
func (a *auth) saveUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Password, Role string
		Allow                []string
		Delete               bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	did := "saved"
	err := a.change(func(users []account) ([]account, error) {
		i := slices.IndexFunc(users, func(u account) bool { return u.Name == in.Name })
		if in.Delete {
			if i < 0 {
				return nil, errors.New("no such user")
			}
			users, did = slices.Delete(users, i, i+1), "deleted"
		} else {
			if in.Role != roleAdmin && in.Role != roleUser {
				return nil, errors.New("role: admin or user")
			}
			if len(in.Allow) > 500 {
				return nil, errors.New("too many clusters")
			}
			for _, c := range in.Allow {
				if sv, profile, ok := strings.Cut(c, "/"); !ok || sv == "" || profile == "" || len(c) > 200 {
					return nil, fmt.Errorf("cluster %q: want server/profile", c)
				}
			}
			if i < 0 {
				if err := validName(in.Name); err != nil {
					return nil, err
				}
				users, i, did = append(users, account{Name: in.Name}), len(users), "added"
			}
			u := &users[i]
			if in.Password != "" || u.hash == "" {
				if err := u.setPassword(in.Password); err != nil {
					return nil, err
				}
			}
			u.Role, u.Allow = in.Role, nil
			if !u.admin() {
				u.Allow = append([]string{}, in.Allow...)
			}
		}
		if !slices.ContainsFunc(users, account.admin) {
			return nil, errors.New("the last admin cannot be deleted or made a user")
		}
		return users, nil
	})
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	log.Printf("users: %s %s %s (%s, %d clusters), from %s", who(r).Name, did, in.Name, in.Role, len(in.Allow), clientIP(r))
	writeJSON(w, map[string]string{})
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

// setPassword (-passwd) adds name to the users file as an admin, or changes the password of
// the login it already is (role and clusters stay); an empty password removes it.
// ponytail: the password is read as a plain line, so a terminal shows it while typed.
func setPassword(file, name string, in io.Reader) error {
	if err := validName(name); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Password for "+name+" (empty = remove the user): ")
	pw, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && pw == "" && !errors.Is(err, io.EOF) {
		return err
	}
	pw = strings.TrimRight(pw, "\r\n")
	users, err := readUsers(file)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(users, func(u account) bool { return u.Name == name })
	switch {
	case pw == "" && i >= 0:
		users = slices.Delete(users, i, i+1)
	case pw != "":
		if i < 0 {
			users, i = append(users, account{Name: name, Role: roleAdmin}), len(users)
		}
		if err := users[i].setPassword(pw); err != nil {
			return err
		}
	}
	return writeUsers(file, users)
}
