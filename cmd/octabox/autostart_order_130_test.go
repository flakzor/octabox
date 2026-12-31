package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func autostartFixture(t *testing.T) (*App, Settings) {
	t.Helper()
	s := testFakeSettings(t, "while :; do sleep 1; done")
	s.AutoStart = true
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(x *Settings) { *x = s }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coreRunner.Stop() })
	return &App{store: store, autostartPending: true}, s
}
func serviceForTest(a *App, action string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	a.serviceAction(w, httptest.NewRequest("POST", "/api/service/"+action, bytes.NewBufferString(`{}`)))
	return w
}
func TestAutostartCanceledByManualStop(t *testing.T) {
	a, _ := autostartFixture(t)
	if w := serviceForTest(a, "stop"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	a.runPendingAutostart()
	if running, _, _, _ := coreRunner.Running(); running {
		t.Fatal("automatic start ignored stop")
	}
}
func TestAutostartReadsCommittedSettings(t *testing.T) {
	a, _ := autostartFixture(t)
	if err := a.store.UpdateSettings(func(s *Settings) { s.LogLevel = "warn" }); err != nil {
		t.Fatal(err)
	}
	a.runPendingAutostart()
	running, _, _, _ := coreRunner.Running()
	if !running {
		t.Fatal("autostart did not start")
	}
	s, _ := coreRunner.activeSnapshot()
	if s.LogLevel != "warn" {
		t.Fatalf("stale snapshot: %s", s.LogLevel)
	}
}
func TestAutostartDisabledBeforeTimer(t *testing.T) {
	a, _ := autostartFixture(t)
	if err := a.store.UpdateSettings(func(s *Settings) { s.AutoStart = false }); err != nil {
		t.Fatal(err)
	}
	a.runPendingAutostart()
	if running, _, _, _ := coreRunner.Running(); running {
		t.Fatal("started with autostart disabled")
	}
}
func TestAutostartSerializesInFlightSettings(t *testing.T) {
	a, s := autostartFixture(t)
	ready := filepath.Join(s.ConfigDir, "ready")
	release := filepath.Join(s.ConfigDir, "release")
	script := "#!/bin/sh\nif [ \"$1\" = check ]; then touch '" + ready + "'; while [ ! -e '" + release + "' ]; do sleep 0.02; done; exit 0; fi\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(s.CorePath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { a.runPendingAutostart(); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("check not reached")
		}
		time.Sleep(10 * time.Millisecond)
	}
	current, _ := a.store.Snapshot()
	current.LogLevel = "warn"
	body, _ := json.Marshal(current)
	saved := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		a.updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(body)))
		saved <- w
	}()
	select {
	case <-saved:
		t.Fatal("settings saved while autostart was in progress")
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("start timed out")
	}
	select {
	case w := <-saved:
		if w.Code != 200 {
			t.Fatalf("save: %d %s", w.Code, w.Body.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("save timed out")
	}
	current, _ = a.store.Snapshot()
	active, _ := coreRunner.activeSnapshot()
	if current.LogLevel != "warn" || active.LogLevel != "warn" {
		t.Fatalf("settings mismatch: saved=%s active=%s", current.LogLevel, active.LogLevel)
	}
}
