package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostAllowed(t *testing.T) {
	mk := func(host string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		return r
	}
	for _, c := range []struct {
		host   string
		listen string
		extra  []string
		want   bool
	}{
		{"192.168.1.1:9090", "0.0.0.0:9090", nil, true},
		{"192.168.1.1", "0.0.0.0:9090", nil, true},
		{"[fd00::1]:9090", "0.0.0.0:9090", nil, true},
		{"localhost:9090", "0.0.0.0:9090", nil, true},
		{"evil.example:9090", "0.0.0.0:9090", nil, false},
		{"evil.example", "0.0.0.0:9090", nil, false},
		{"", "0.0.0.0:9090", nil, false},
		{"router.local:9090", "router.local:9090", nil, true},
		{"router.local:9090", "0.0.0.0:9090", []string{"router.local"}, true},
		{"Router.Local:9090", "0.0.0.0:9090", []string{"router.local"}, true},
		{"other.local:9090", "router.local:9090", nil, false},
		{"sub.router.local:9090", "0.0.0.0:9090", []string{"router.local"}, false},
	} {
		if got := hostAllowed(mk(c.host), c.listen, c.extra); got != c.want {
			t.Fatalf("hostAllowed(%q, %q, %v) = %v, want %v", c.host, c.listen, c.extra, got, c.want)
		}
	}
}

func TestNormalizeWebAllowedHosts(t *testing.T) {
	got, err := normalizeWebAllowedHosts([]string{" Router.Local:9090 ", "192.168.1.5:9090", "router.local", "", "[fd00::9]:9090"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"router.local", "192.168.1.5", "fd00::9"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if _, err := normalizeWebAllowedHosts([]string{"bad host!"}); err == nil {
		t.Fatal("invalid hostname accepted")
	}
}

func TestHostGuardMiddleware(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	h := a.hostGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	ok := httptest.NewRequest("GET", "/", nil)
	ok.Host = "192.168.1.1:9090"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, ok)
	if w.Code != 204 {
		t.Fatalf("IP Host rejected: %d", w.Code)
	}
	bad := httptest.NewRequest("GET", "/", nil)
	bad.Host = "evil.example:9090"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, bad)
	if w.Code != 403 {
		t.Fatalf("foreign Host allowed: %d", w.Code)
	}
}
