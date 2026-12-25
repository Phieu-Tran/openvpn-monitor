package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentTLS(t *testing.T) {
	const token = "0123456789abcdef"
	var seen []string // Authorization headers that reached the server
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = append(seen, r.Header.Get("Authorization")) })
	agent := httptest.NewUnstartedServer(h)
	var err error
	if agent.TLS, err = ServerTLS(token); err != nil {
		t.Fatal(err)
	}
	agent.StartTLS()
	defer agent.Close()

	if code, _, err := Get(Client(token), agent.URL, token); err != nil || code != 200 || len(seen) != 1 || seen[0] != "Bearer "+token {
		t.Fatalf("same token: %d %v %v", code, err, seen)
	}
	// Another token: the connection stops before the request, so nothing leaks.
	seen = nil
	if _, _, err := Get(Client("fedcba9876543210"), agent.URL, "fedcba9876543210"); err == nil || !strings.Contains(err.Error(), "not the agent's key") {
		t.Errorf("other token: %v", err)
	}
	// Someone in between, with a certificate of their own.
	other := httptest.NewTLSServer(h)
	defer other.Close()
	if _, _, err := Get(Client(token), other.URL, token); err == nil || !strings.Contains(err.Error(), "not the agent's key") {
		t.Errorf("other certificate: %v", err)
	}
	// Plain HTTP is not served.
	if code, _, _ := Get(Client(token), strings.Replace(agent.URL, "https", "http", 1), token); code != 400 {
		t.Errorf("plain http: %d", code)
	}
	if len(seen) != 0 {
		t.Errorf("the token reached the wrong side: %v", seen)
	}
}
