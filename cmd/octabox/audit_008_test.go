package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const auditUUID = "00000000-0000-4000-8000-000000000001"

func TestAudit008UnreferencedOutboundIsolated(t *testing.T) {
	p := Profile{ID: "unused", Type: "vless", Name: "bad", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", Flow: "nonsense"}}
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "socks", Type: "socks", Listen: "127.0.0.1", Port: 1080, Enabled: true, Target: "direct"}}
	cfg, err := buildConfig(s, []Profile{p})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["outbounds"].([]interface{})) != 1 {
		t.Fatal(cfg)
	}
	s.Inbounds[0].Target = p.ID
	if _, err = buildConfig(s, []Profile{p}); err == nil {
		t.Fatal("invalid flow accepted")
	}
}
func TestAudit008StrictLinks(t *testing.T) {
	base := "vless://" + auditUUID + "@example.com:443?security=tls&"
	for _, s := range []string{base + "flow=bad", base + "insecure=maybe", base + "peer=one.example&sni=two.example", base + "sni=example.com&sni=other.com", base + "alpn=h2,,h3", "trojan://abc:xyz@example.com:443", "anytls://abc:xyz@example.com:443"} {
		p, e := parseAnyLink(s)
		if e == nil {
			_, e = buildOutbound(*p)
		}
		if e == nil {
			t.Errorf("accepted %s", s)
		}
	}
	for _, s := range []string{"trojan://abc%3Axyz@example.com:443", "anytls://abc%3Axyz@example.com:443"} {
		p, e := parseAnyLink(s)
		if e != nil {
			t.Fatal(e)
		}
		out, e := buildOutbound(*p)
		if e != nil || out["password"] != "abc:xyz" {
			t.Fatal(out, e)
		}
	}
}
func TestAudit008UnknownWarningsAndRejectImport(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	send := func(link string) map[string]json.RawMessage {
		data, _ := json.Marshal(map[string]string{"link": link})
		w := httptest.NewRecorder()
		a.importLink(w, httptest.NewRequest("POST", "/api/import", bytes.NewReader(data)))
		var v map[string]json.RawMessage
		json.Unmarshal(w.Body.Bytes(), &v)
		return v
	}
	bad := send("vless://" + auditUUID + "@example.com:443?security=bad")
	if string(bad["imported"]) != "[]" {
		t.Fatal(bad)
	}
	result := send("vless://" + auditUUID + "@example.com:443?security=tls&foo=bar")
	if !strings.Contains(string(result["imported"]), "foo") {
		t.Fatal(result)
	}
	_, profiles := a.store.Snapshot()
	if len(profiles) != 1 || len(profiles[0].Warnings) == 0 {
		t.Fatal(profiles)
	}
}
func TestAudit008DisableLegacyInvalid(t *testing.T) {
	store := NewStore(t.TempDir())
	p := Profile{ID: "", Name: "old", Enabled: true, Type: "vless", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "bad"}}
	if err := store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	p.Enabled = false
	data, _ := json.Marshal(p)
	a := &App{store: store}
	w := httptest.NewRecorder()
	a.upsertProfile(w, httptest.NewRequest("PUT", "/api/profiles/"+p.ID, bytes.NewReader(data)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	saved, _ := store.GetProfile(p.ID)
	if saved.Enabled {
		t.Fatal("still enabled")
	}
}
func TestAudit008LinkPreviewDoesNotMutate(t *testing.T) {
	s := NewStore(t.TempDir())
	p := Profile{Enabled: true, Type: "vless", Name: "n", Link: "original", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", ALPN: "h2,h3"}}
	if e := s.UpsertProfile(&p); e != nil {
		t.Fatal(e)
	}
	a := &App{store: s}
	body, _ := json.Marshal(map[string]string{"id": p.ID})
	w := httptest.NewRecorder()
	a.previewProfileLink(w, httptest.NewRequest("POST", "/api/link-preview", bytes.NewReader(body)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "h2%2Ch3") {
		t.Fatal(w.Body)
	}
	old, _ := s.GetProfile(p.ID)
	if old.Link != "original" {
		t.Fatal(old.Link)
	}
}
func TestAudit008BoundedLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	writer := &boundedLogWriter{file: f, limit: 10}
	io.WriteString(writer, "0123456789")
	io.WriteString(writer, "new")
	current, _ := os.ReadFile(path)
	backup, _ := os.ReadFile(path + ".1")
	if string(current) != "new" || string(backup) != "0123456789" {
		t.Fatalf("%q %q", current, backup)
	}
}

func TestAudit008LegacyWarningsAndDisableFromState(t *testing.T) {
	s := NewStore(t.TempDir())
	p := Profile{Name: "old", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "bad"}}
	if err := s.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	w := httptest.NewRecorder()
	a.state(w, httptest.NewRequest("GET", "/api/state", nil))
	var data struct {
		Profiles []Profile `json:"profiles"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Profiles) != 1 || len(data.Profiles[0].Warnings) == 0 {
		t.Fatal(w.Body.String())
	}
	p = data.Profiles[0]
	p.Enabled = false
	body, _ := json.Marshal(p)
	w = httptest.NewRecorder()
	a.upsertProfile(w, httptest.NewRequest("PUT", "/api/profiles/"+p.ID, bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}
