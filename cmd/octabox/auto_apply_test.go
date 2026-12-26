package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoApplyInboundAndDependency(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	p := Profile{Type: "vless", Name: "bound", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", Network: "tcp"}}
	if err := store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateSettings(func(v *Settings) { v.Inbounds[0].Target = p.ID }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	s, ps := store.Snapshot()
	if err := coreRunner.Start(s, ps); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	_, pid, _, _ := coreRunner.Running()
	p.Enabled = false
	err := a.saveProfileApplied(&p, true)
	if err == nil || !strings.Contains(err.Error(), "test") {
		t.Fatalf("dependency: %v", err)
	}
	if _, got, _, _ := coreRunner.Running(); got != pid {
		t.Fatal("dependency caused restart")
	}
	invoke := func(action string, enabled bool) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]interface{}{"id": "test", "action": action, "enabled": enabled})
		w := httptest.NewRecorder()
		a.inboundAction(w, httptest.NewRequest("POST", "/api/inbound-action", bytes.NewReader(b)))
		return w
	}
	if w := invoke("set-enabled", false); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ := store.Snapshot()
	if after.Inbounds[0].Enabled {
		t.Fatal("not disabled")
	}
	if running, newpid, _, _ := coreRunner.Running(); !running || newpid == pid {
		t.Fatal("kernel not restarted")
	}
	if err := a.saveProfileApplied(&p, true); err != nil {
		t.Fatal(err)
	}
	if w := invoke("set-enabled", true); w.Code == 200 {
		t.Fatal("enabled disabled target")
	}
	if w := invoke("delete", false); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ = store.Snapshot()
	if len(after.Inbounds) != 0 {
		t.Fatal(after.Inbounds)
	}
	if err := a.deleteProfileApplied(p.ID, true); err != nil {
		t.Fatal(err)
	}
}

func TestAutoApplyRollbackOnStartFailure(t *testing.T) {
	s := testFakeSettings(t, `grep -q '12346' "$3" && exit 1; while :; do sleep 1; done`)
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	if err := coreRunner.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	_, pid, _, _ := coreRunner.Running()
	// Start failure occurs only after preflight passed; old running core is restored.
	next := s
	next.Inbounds = cloneJSON(s.Inbounds)
	next.Inbounds[0].Port = 12346
	a := &App{store: store}
	data, _ := json.Marshal(next)
	w := httptest.NewRecorder()
	a.updateSettings(w, httptest.NewRequest("POST", "/api/settings?apply=1", bytes.NewReader(data)))
	if w.Code == 200 || !strings.Contains(w.Body.String(), "восстановлено") {
		t.Fatal(w.Code, w.Body.String())
	}
	after, _ := store.Snapshot()
	if after.Inbounds[0].Port != 12345 {
		t.Fatal("failed change persisted")
	}
	if running, newpid, _, _ := coreRunner.Running(); !running || newpid == pid {
		t.Fatal("old process not restored")
	}
	b, err := os.ReadFile(filepath.Join(s.ConfigDir, "config.json"))
	if err != nil || bytes.Contains(b, []byte("12346")) {
		t.Fatal("generated config not restored", err)
	}
}

func TestAutoApplyEmptyInboundsRealCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("real core not configured")
	}
	s := DefaultSettings()
	s.CorePath = core
	s.ConfigDir = t.TempDir()
	s.Inbounds = []ManagedInbound{}
	if err := checkCandidate(s, nil); err != nil {
		t.Fatal(err)
	}
}
