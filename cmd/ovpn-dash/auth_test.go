package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// /metrics: only the token in the file gets in, and no usable token means nobody.
func TestBearer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "metrics.token")
	h := bearer(file, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("data")) })
	try := func(header string, want int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/metrics", nil)
		r.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != want || (want != 200 && strings.Contains(w.Body.String(), "data")) {
			t.Errorf("%q: %d, want %d", header, w.Code, want)
		}
	}
	try("", 401) // no file
	try("Bearer ", 401)
	os.WriteFile(file, nil, 0o600)
	try("Bearer ", 401) // empty file
	os.WriteFile(file, []byte("0123456789abcdef\n"), 0o600)
	try("Bearer 0123456789abcdef", 200)
	try("Bearer 0123456789abcdeX", 401)
	try("0123456789abcdef", 401)
	try("", 401)
	os.WriteFile(file, []byte("fedcba9876543210\n"), 0o600) // changed: no restart
	try("Bearer 0123456789abcdef", 401)
	try("Bearer fedcba9876543210", 200)
}

func TestAuth(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users")
	// no users file: nothing is open
	w0 := httptest.NewRecorder()
	newAuth(file).wrap(http.NotFoundHandler()).ServeHTTP(w0, httptest.NewRequest("GET", "/api/sessions", nil))
	if w0.Code != 401 || newAuth(file).hasUsers() {
		t.Fatalf("no users file: %d", w0.Code)
	}
	if err := setPassword(file, "an", strings.NewReader("short\n")); err == nil {
		t.Fatal("short password accepted")
	}
	for _, u := range []string{"an", "binh"} {
		if err := setPassword(file, u, strings.NewReader("secret-"+u+"\n")); err != nil {
			t.Fatal(err)
		}
	}
	a := newAuth(file)
	var noted []string
	a.record = func(user, ip string, ok bool) { noted = append(noted, user+map[bool]string{true: "+", false: "-"}[ok]) }
	if !a.hasUsers() {
		t.Fatal("users not seen")
	}
	mux := http.NewServeMux()
	a.routes(mux)
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("data")) })
	h := a.wrap(mux)
	do := func(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := do("GET", "/api/sessions", "", nil); w.Code != 401 {
		t.Fatalf("no cookie: %d", w.Code)
	}
	if w := do("POST", "/api/login", `{"user":"an","password":"secret-binh"}`, nil); w.Code != 401 {
		t.Fatalf("wrong password: %d", w.Code)
	}
	w := do("POST", "/api/login", `{"user":"an","password":"secret-an"}`, nil)
	if w.Code != 200 || len(w.Result().Cookies()) != 1 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	c := w.Result().Cookies()[0]
	if strings.Join(noted, " ") != "an- an+" {
		t.Fatalf("recorded: %v", noted)
	}
	if w := do("GET", "/api/sessions", "", c); w.Code != 200 || w.Body.String() != "data" {
		t.Fatalf("with cookie: %d", w.Code)
	}
	if w := do("GET", "/api/me", "", c); !strings.Contains(w.Body.String(), `"user":"an"`) {
		t.Fatalf("me: %s", w.Body)
	}
	forged := *c
	forged.Value = strings.Replace(c.Value, c.Value[:strings.IndexByte(c.Value, '.')], "YmluaA", 1) // "binh"
	if w := do("GET", "/api/sessions", "", &forged); w.Code != 401 {
		t.Fatalf("forged name: %d", w.Code)
	}
	// a new password (or removing the user) ends the session; other users are kept
	setPassword(file, "an", strings.NewReader("\n"))
	if w := do("GET", "/api/sessions", "", c); w.Code != 401 {
		t.Fatalf("removed user: %d", w.Code)
	}
	if _, ok := a.find("binh"); !ok {
		t.Fatal("remove touched the wrong user")
	}
	if _, ok := a.find("an"); ok {
		t.Fatal("an not removed")
	}
}
