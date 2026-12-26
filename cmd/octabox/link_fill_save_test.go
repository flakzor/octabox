package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStructuredLinkFillSave(t *testing.T) {
	s := NewStore(t.TempDir())
	a := &App{store: s}
	old, err := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?security=tls#old")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.UpsertProfile(old); err != nil {
		t.Fatal(err)
	}
	next, err := parseVLESS("vless://00000000-0000-4000-8000-000000000002@new.example:443?security=tls#new")
	if err != nil {
		t.Fatal(err)
	}
	edited := cloneJSON(*old)
	edited.Link = next.Link
	edited.VLESS = next.VLESS
	edited.VLESS.Server = "adjusted.example"
	edited.Name = "name retained"
	call := func(p Profile) *httptest.ResponseRecorder {
		b, _ := json.Marshal(p)
		w := httptest.NewRecorder()
		a.upsertProfile(w, httptest.NewRequest("PUT", "/api/profiles/"+old.ID+"?structured=1", strings.NewReader(string(b))))
		return w
	}
	w := call(edited)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	stored, _ := s.GetProfile(old.ID)
	if stored.VLESS.Server != "adjusted.example" || stored.Link != next.Link || stored.Name != "name retained" {
		t.Fatalf("lost fields: %#v", stored)
	}
	bad := cloneJSON(stored)
	bad.Link = "trojan://password@example.com:443"
	bad.VLESS.Server = "evil.example"
	w = call(bad)
	if w.Code != 400 {
		t.Fatalf("mismatched link %d %s", w.Code, w.Body.String())
	}
	stored, _ = s.GetProfile(old.ID)
	if stored.VLESS.Server != "adjusted.example" {
		t.Fatal("invalid save changed profile")
	}
}
