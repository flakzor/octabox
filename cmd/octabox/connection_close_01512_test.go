package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCloseAllConnectionsController(t *testing.T) {
	var calls int
	code := http.StatusNoContent
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodDelete || r.URL.Path != "/connections" || r.Header.Get("Authorization") != "Bearer local-secret" {
			t.Errorf("unexpected controller request %s %s", r.Method, r.URL)
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(code)
	}))
	defer server.Close()
	old := coreRunner
	defer func() { coreRunner = old }()
	coreRunner = &Runner{cmd: &exec.Cmd{Process: &os.Process{Pid: 42}}, startedAt: time.Unix(100, 0), groupController: groupController{addr: strings.TrimPrefix(server.URL, "http://"), secret: "local-secret"}}
	a := &App{}
	run := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.closeConnections(w, httptest.NewRequest("POST", "/api/connections/close-all", strings.NewReader(body)))
		return w
	}
	if w := run(`{}`); w.Code != 400 || calls != 0 {
		t.Fatalf("unconfirmed: %d calls=%d", w.Code, calls)
	}
	if w := run(`{"confirm":true}`); w.Code != 200 || calls != 1 || strings.Contains(w.Body.String(), "local-secret") {
		t.Fatalf("success: %d %s", w.Code, w.Body.String())
	}
	code = 500
	if w := run(`{"confirm":true}`); w.Code != 502 || calls != 2 {
		t.Fatalf("failed controller: %d", w.Code)
	}
	coreRunner.mu.Lock()
	coreRunner.cmd = nil
	coreRunner.mu.Unlock()
	if w := run(`{"confirm":true}`); w.Code != 409 || calls != 2 {
		t.Fatalf("stopped: %d calls=%d", w.Code, calls)
	}
}

func TestCloseAllConnectionsRequiresAuthenticationAndJSON(t *testing.T) {
	a := &App{}
	h := a.routes()
	r := httptest.NewRequest("POST", "http://example.test/api/connections/close-all", strings.NewReader(`{"confirm":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("unauthenticated request: %d", w.Code)
	}
	r = httptest.NewRequest("POST", "http://example.test/api/connections/close-all", strings.NewReader(`{"confirm":true}`))
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Origin", "http://evil.test")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code < 400 {
		t.Fatalf("unsafe request: %d", w.Code)
	}
}
