package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestConnectionStatusReadOnlyAndNoStaleCore(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer abc" {
			t.Errorf("unexpected controller request: %s %s", r.Method, r.URL)
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `{"uploadTotal":42,"downloadTotal":73,"connections":[{"id":"old","metadata":{"network":"tcp","type":"socks/in","host":"old.example"},"start":"2026-01-01T00:00:00Z","chains":["direct"]},{"id":"new","metadata":{"network":"udp","type":"socks/in","host":"new.example"},"start":"2026-01-02T00:00:00Z","chains":["fallback-g"]}]}`)
	}))
	defer server.Close()
	oldRunner := coreRunner
	defer func() { coreRunner = oldRunner }()
	coreRunner = &Runner{cmd: &exec.Cmd{Process: &os.Process{Pid: 42}}, startedAt: time.Unix(100, 0), groupController: groupController{addr: strings.TrimPrefix(server.URL, "http://"), secret: "abc"}, activeSettings: Settings{Inbounds: []ManagedInbound{{ID: "in", Name: "Дом", Type: "socks", Enabled: true}}, Groups: []FallbackGroup{{ID: "g", Name: "Резерв"}}}}
	a := &App{}
	rr := httptest.NewRecorder()
	a.connectionStatus(rr, httptest.NewRequest("GET", "/api/connections-status", nil))
	if rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing no-store")
	}
	var s connectionSnapshot
	if err := json.Unmarshal(rr.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Available || s.Count != 2 || s.Upload != 42 || s.Download != 73 || s.Connections[0].ID != "new" {
		t.Fatalf("unexpected snapshot %+v", s)
	}
	if len(s.Inbounds) != 1 || s.Inbounds[0].ID != "in" || s.Outbounds[0].ID != "fallback-g" {
		t.Fatalf("missing mapping %+v", s)
	}
	if strings.Contains(rr.Body.String(), "abc") {
		t.Fatal("secret exposed")
	}
	coreRunner.mu.Lock()
	coreRunner.cmd = nil
	coreRunner.mu.Unlock()
	rr = httptest.NewRecorder()
	a.connectionStatus(rr, httptest.NewRequest("GET", "/api/connections-status", nil))
	if err := json.Unmarshal(rr.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.Available || s.Reason != "stopped" {
		t.Fatalf("stale data: %+v", s)
	}
}
func TestConnectionControllerForDirectInbound(t *testing.T) {
	d := t.TempDir()
	src := d + "/source.json"
	if err := os.WriteFile(src, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "i", Type: "socks", Enabled: true, Target: "direct"}}
	path, dir, ctl, err := prepareGroupController(s, nil, src, "")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if path == src || ctl.addr == "" {
		t.Fatal("monitor not enabled for direct inbound")
	}
}
