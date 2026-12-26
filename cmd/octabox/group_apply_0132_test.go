package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestGroupApplyRestartsOnlyForEffectiveChanges(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	p := Profile{Type: "vless", Name: "server", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", Network: "tcp"}}
	if err := store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	current, profiles := store.Snapshot()
	if err := coreRunner.Start(current, profiles); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	_, pid, _, _ := coreRunner.Running()
	app := &App{store: store}
	save := func(next Settings, query string, wantRestart bool) {
		t.Helper()
		data, _ := json.Marshal(next)
		w := httptest.NewRecorder()
		app.updateSettings(w, httptest.NewRequest("POST", "/api/settings"+query, bytes.NewReader(data)))
		if w.Code != 200 {
			t.Fatalf("save failed: %d %s", w.Code, w.Body.String())
		}
		var result struct {
			CoreRestarted bool `json:"coreRestarted"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		running, newPID, _, _ := coreRunner.Running()
		if !running {
			t.Fatal("core stopped")
		}
		if result.CoreRestarted != wantRestart || (newPID != pid) != wantRestart {
			t.Fatalf("want restart=%v; got response=%v pids %d -> %d", wantRestart, result.CoreRestarted, pid, newPID)
		}
		pid = newPID
	}
	current.Groups = []FallbackGroup{{ID: "g1", Name: "unused", Profiles: []string{p.ID}, BlacklistTimeout: "5s"}}
	save(current, "?apply=1&skipUnchanged=1", false)
	saved, _ := store.Snapshot()
	if len(saved.Groups) != 1 {
		t.Fatal("group not saved")
	}
	current.Groups[0].BlacklistTimeout = "8s"
	save(current, "?apply=1&skipUnchanged=1", false)
	current.Inbounds[0].Target = "group:g1"
	save(current, "?apply=1&skipUnchanged=1", true)
	current.Groups[0].Name = "renamed only"
	save(current, "?apply=1&skipUnchanged=1", false)
	save(current, "?apply=1&skipUnchanged=1", false)
	current.Groups[0].BlacklistTimeout = "9s"
	save(current, "?apply=1&skipUnchanged=1", true)
	// Pending changes in the store must not be confused with active runtime state.
	current.Inbounds[0].Port = 12346
	save(current, "", false)
	current.Groups[0].Name = "another rename"
	save(current, "?apply=1&skipUnchanged=1", true)
	// Existing endpoint behaviour is unchanged when skipUnchanged is omitted.
	save(current, "?apply=1", true)
}
