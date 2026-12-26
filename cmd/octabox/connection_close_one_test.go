package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCloseOneSafetyAndController(t *testing.T) {
	id := "12345678-1234-4234-8234-123456789abc"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "DELETE" || r.URL.Path != "/connections/"+id || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("bad request %s %s", r.Method, r.URL)
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	old := coreRunner
	defer func() { coreRunner = old }()
	start := time.Unix(100, 0)
	coreRunner = &Runner{cmd: &exec.Cmd{Process: &os.Process{Pid: 42}}, startedAt: start, groupController: groupController{addr: strings.TrimPrefix(server.URL, "http://"), secret: "secret"}}
	a := &App{}
	run := func(body string) int {
		w := httptest.NewRecorder()
		a.closeOneConnection(w, httptest.NewRequest("POST", "/api/connections/close", strings.NewReader(body)))
		return w.Code
	}
	core := start.UTC().Format(time.RFC3339Nano)
	if run(fmt.Sprintf(`{"confirm":true,"id":"../../connections","coreId":%q}`, core)) != 400 || calls != 0 {
		t.Fatal("invalid ID")
	}
	if run(fmt.Sprintf(`{"confirm":true,"id":%q,"coreId":"stale"}`, id)) != 409 || calls != 0 {
		t.Fatal("stale core")
	}
	if run(fmt.Sprintf(`{"id":%q,"coreId":%q}`, id, core)) != 400 || calls != 0 {
		t.Fatal("unconfirmed")
	}
	if run(fmt.Sprintf(`{"confirm":true,"id":%q,"coreId":%q}`, id, core)) != 200 || calls != 1 {
		t.Fatal("not closed")
	}
	r := httptest.NewRequest("POST", "http://example.test/api/connections/close", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.test")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("unauthenticated: %d", w.Code)
	}
}
