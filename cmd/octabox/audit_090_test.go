package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test090VisionTLSAndURL(t *testing.T) {
	p := Profile{ID: "v", Name: "v", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "none", Network: "tcp", Flow: "xtls-rprx-vision"}}
	if _, e := buildOutbound(p); e == nil || !strings.Contains(e.Error(), "Vision") {
		t.Fatalf("Vision no TLS: %v", e)
	}
	p.VLESS.Security = "tls"
	if _, e := buildOutbound(p); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"ftp://example.com", "https://user:pass@example.com", "https://example.com/#frag", "https://example.com:99999", "example.com"} {
		if validateTestURL(s) == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{"https://example.com/a?b=c", "http://127.0.0.1:1234/"} {
		if e := validateTestURL(s); e != nil {
			t.Errorf("%s: %v", s, e)
		}
	}
}
func Test090AvoidUnusedProfileRestarts(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if e := store.UpdateSettings(func(x *Settings) { *x = s }); e != nil {
		t.Fatal(e)
	}
	p := Profile{Type: "vless", Name: "unused", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", Network: "tcp"}}
	if e := store.UpsertProfile(&p); e != nil {
		t.Fatal(e)
	}
	ss, ps := store.Snapshot()
	if e := coreRunner.Start(ss, ps); e != nil {
		t.Fatal(e)
	}
	defer coreRunner.Stop()
	_, pid, _, _ := coreRunner.Running()
	p.Name = "renamed"
	p.VLESS.Server = "example.org"
	if e := (&App{store: store}).saveProfileApplied(&p, true); e != nil {
		t.Fatal(e)
	}
	if _, p2, _, _ := coreRunner.Running(); p2 != pid {
		t.Fatal("unused profile restarted core")
	}
	if e := (&App{store: store}).deleteProfileApplied(p.ID, true); e != nil {
		t.Fatal(e)
	}
	if _, p2, _, _ := coreRunner.Running(); p2 != pid {
		t.Fatal("unused profile delete restarted core")
	}
}
func Test090URLCompatibility(t *testing.T) {
	store := NewStore(t.TempDir())
	if e := store.Load(); e != nil {
		t.Fatal(e)
	}
	s, _ := store.Snapshot()
	s.TestURL = "ftp://bad"
	b, _ := json.Marshal(s)
	w := httptest.NewRecorder()
	(&App{store: store}).updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
	if w.Code != 400 {
		t.Fatalf("invalid url accepted %d", w.Code)
	}
}

func Test090SameOriginOnMutations(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		r := httptest.NewRequest(method, "http://router.local/api/settings", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://evil.local")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("%s cross-origin returned %d", method, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://router.local/api/settings", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 415 {
		t.Errorf("non-JSON returned %d", w.Code)
	}
}
