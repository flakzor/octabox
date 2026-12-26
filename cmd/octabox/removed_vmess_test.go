package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVMessNewProfilesRejectedAndOldPreserved(t *testing.T) {
	if _, err := parseAnyLink("vmess://anything"); err == nil || !strings.Contains(err.Error(), "не поддерживается") {
		t.Fatalf("vmess import: %v", err)
	}
	store := NewStore(t.TempDir())
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	profile := Profile{Name: "legacy", Type: "vmess", VMess: &VMessOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Network: "tcp"}}
	b, _ := json.Marshal(profile)
	rec := httptest.NewRecorder()
	(&App{store: store}).upsertProfile(rec, httptest.NewRequest("POST", "/api/profiles", bytes.NewReader(b)))
	if rec.Code != 400 {
		t.Fatalf("new VMess accepted: %d %s", rec.Code, rec.Body.String())
	}
	if err := store.UpsertProfile(&profile); err != nil {
		t.Fatal(err)
	}
	reloaded := NewStore(store.dir)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.GetProfile(profile.ID)
	if !ok || got.VMess == nil || got.VMess.UUID != profile.VMess.UUID {
		t.Fatal("old profile lost")
	}
}
