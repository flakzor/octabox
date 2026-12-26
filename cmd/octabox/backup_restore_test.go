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

func TestBackupPreviewRestoreAndPrivacy(t *testing.T) {
	root := t.TempDir()
	core := filepath.Join(root, "core")
	if err := os.WriteFile(core, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s := NewStore(root)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(v *Settings) {
		v.CorePath = core
		v.ConfigDir = root
		v.LogFile = filepath.Join(root, "log")
		v.Inbounds = []ManagedInbound{}
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	settings, _ := s.Snapshot()
	settings.AutoStart = true
	settings.CorePath = "/untrusted"
	settings.WebListen = "203.0.113.1:1234"
	ps := []Profile{}
	data, _ := json.Marshal(backupData{Version: "0.3.7", Settings: &settings, Profiles: &ps})
	call := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.restoreBackup(w, httptest.NewRequest("POST", url, bytes.NewReader(data)))
		return w
	}
	w := call("/api/restore?preview=1")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	got, _ := s.Snapshot()
	if got.AutoStart {
		t.Fatal("preview changed settings")
	}
	w = call("/api/restore")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	got, _ = s.Snapshot()
	if !got.AutoStart || got.CorePath != core || got.WebListen != "0.0.0.0:9090" {
		t.Fatalf("%+v", got)
	}
	log := filepath.Join(root, "log")
	os.WriteFile(log, []byte("ERROR secret-credentials user@example.com\n"), 0600)
	w = httptest.NewRecorder()
	a.diagnostics(w, httptest.NewRequest("GET", "/api/diagnostics", nil))
	if strings.Contains(w.Body.String(), "secret-credentials") || strings.Contains(w.Body.String(), "user@example.com") {
		t.Fatal(w.Body.String())
	}
}
func TestBackupRejectsInvalidWithoutChangingStore(t *testing.T) {
	s := NewStore(t.TempDir())
	s.Load()
	a := &App{store: s}
	w := httptest.NewRecorder()
	a.restoreBackup(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"settings":{},"profiles":null}`)))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
