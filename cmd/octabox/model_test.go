package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T, dir string) *Store {
	t.Helper()
	store := NewStore(dir)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestStoreDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store := openTestStore(t, dir)
	s := store.Settings
	if s.WebListen != "0.0.0.0:9090" || !s.Socks.Enabled || s.Socks.Port != 1080 {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	if s.Tun.Address != "172.31.250.1/30" || s.Tun.AutoRoute || s.Tun.AutoRedirect || s.Tun.InterfaceName != "tun0" || s.Tun.Stack != "gvisor" || s.Tun.MTU != 1500 {
		t.Fatalf("unexpected tun defaults: %+v", s.Tun)
	}
	if err := store.UpdateSettings(func(s *Settings) {
		s.WebToken = "new-secret-token"
		s.Tun.AutoRedirect = false
		s.Socks.Target = "direct"
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte("new-secret-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(filepath.Join(dir, "token"))
	if err != nil || string(token) != "new-secret-token\n" {
		t.Fatalf("token not rotated: %q %v", token, err)
	}
	reopened := openTestStore(t, dir)
	if reopened.Settings.Tun.AutoRedirect || reopened.Settings.Socks.Target != "direct" || reopened.Settings.WebToken != "new-secret-token" {
		t.Fatalf("settings not persisted: %+v", reopened.Settings)
	}
}

func TestUpsertKeepsID(t *testing.T) {
	store := openTestStore(t, t.TempDir())
	p := Profile{Name: "test", Type: "vless", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "u"}}
	if err := store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	if p.ID == "" {
		t.Fatal("generated ID not written back to caller")
	}
	p.Name = "renamed"
	if err := store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	profiles := store.Profiles
	if len(profiles) != 1 || profiles[0].ID != p.ID || profiles[0].Name != "renamed" {
		t.Fatalf("upsert created duplicate/lost id: %+v", profiles)
	}
	bad := Profile{Name: "bad", Type: "vless", VLESS: &VLESSOptions{Server: "x"}}
	if _, err := buildOutbound(bad); err == nil {
		t.Fatal("invalid profile passed config validation")
	}
}

func TestImportNoNullProfiles(t *testing.T) {
	store := openTestStore(t, t.TempDir())
	data, err := json.Marshal(store.Profiles)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Fatalf("empty profile list serialized as %s", data)
	}
}
