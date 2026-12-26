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

func ubuntuTest(t *testing.T) {
	t.Helper()
	old := distribution
	distribution = "ubuntu"
	t.Cleanup(func() { distribution = old })
}
func TestUbuntuDefaultsOnlySOCKSAndRejectTUN(t *testing.T) {
	ubuntuTest(t)
	s := DefaultSettings()
	if len(s.Inbounds) != 1 || s.Inbounds[0].Type != "socks" || s.Inbounds[0].Listen != "127.0.0.1" || s.Inbounds[0].Target != "direct" {
		t.Fatalf("bad defaults: %+v", s.Inbounds)
	}
	if s.ConfigDir != "/etc/octabox" || s.CorePath != "/usr/libexec/octabox/sing-box-extended" || s.CorePidFile != "/run/octabox/core.pid" {
		t.Fatalf("bad paths: %+v", s)
	}
	if _, err := buildConfig(s, nil); err != nil {
		t.Fatal(err)
	}
	s.Inbounds = append(s.Inbounds, ManagedInbound{ID: "tun", Type: "tun", Enabled: false})
	if _, err := buildConfig(s, nil); err == nil || !strings.Contains(err.Error(), "TUN") {
		t.Fatal("TUN accepted")
	}
}
func TestUbuntuBackupWithTUNIsRejectedWithoutMutation(t *testing.T) {
	ubuntuTest(t)
	dir := t.TempDir()
	store := NewStore(dir)
	s := DefaultSettings()
	s.ConfigDir = dir
	store.Settings = s
	before := cloneJSON(s)
	b := cloneJSON(s)
	b.Inbounds = append(b.Inbounds, ManagedInbound{ID: "tun", Type: "tun", Enabled: false})
	profiles := []Profile{}
	raw, _ := json.Marshal(backupData{Version: "0.12.0", Settings: &b, Profiles: &profiles})
	a := &App{store: store}
	w := httptest.NewRecorder()
	a.restoreBackup(w, httptest.NewRequest("POST", "/api/restore?preview=1", bytes.NewReader(raw)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "TUN") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	after, _ := store.Snapshot()
	if len(after.Inbounds) != len(before.Inbounds) {
		t.Fatal("store modified")
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); !os.IsNotExist(err) {
		t.Fatal("wrote settings")
	}
}
func TestUbuntuInspectDEBAndRejectIPK(t *testing.T) {
	ubuntuTest(t)
	deb := "/home/user/releases/sbx-panel_0.12.0_amd64.deb"
	if _, err := os.Stat(deb); os.IsNotExist(err) {
		t.Skip("deb not built")
	}
	info, err := inspectDEB(deb)
	if err != nil || info.Version != "0.12.0" || info.Architecture != "amd64" {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err = inspectDEB("/home/user/releases/sbx-keenetic_0.12.0_aarch64-3.10.ipk"); err == nil {
		t.Fatal("IPK accepted as DEB")
	}
}
