package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRealityLinkHybridAndWarning(t *testing.T) {
	base := "vless://00000000-0000-4000-8000-000000000001@example.com:443?security=reality&fp=chrome&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&spx=%2F&support-x25519mlkem768="
	for _, v := range []struct {
		input string
		want  bool
	}{{"true", true}, {"1", true}, {"false", false}, {"0", false}} {
		p, e := parseVLESS(base + v.input)
		if e != nil {
			t.Fatal(e)
		}
		out, e := buildVLESSOutbound(*p)
		if e != nil {
			t.Fatal(e)
		}
		got := out["tls"].(map[string]interface{})["reality"].(map[string]interface{})["support_x25519mlkem768"]
		if got != v.want {
			t.Fatalf("%s: %v", v.input, got)
		}
		warnings := profileWarnings(*p)
		if len(warnings) != 0 {
			t.Fatal(warnings)
		}
		link, e := encodeVLESS(p)
		if e != nil || !strings.Contains(link, "spx=%2F") || !strings.Contains(link, "support-x25519mlkem768="+v.input) {
			t.Fatal(link, e)
		}
		if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
			s := DefaultSettings()
			s.CorePath = core
			s.ConfigDir = t.TempDir()
			s.Inbounds = []ManagedInbound{{ID: "sock", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 12001, Target: "direct"}}
			p.ID = "reality"
			p.Enabled = true
			s.Inbounds[0].Target = p.ID
			if e := checkCandidate(s, []Profile{*p}); e != nil {
				t.Fatal("bundled core check:", e)
			}
		}
	}
	p, e := parseVLESS(base + "garbage")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = buildVLESSOutbound(*p); e == nil {
		t.Fatal("invalid bool accepted")
	}
}
func TestOldStoredWarningRecalculated(t *testing.T) {
	p, e := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?security=reality&fp=chrome&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&spx=%2F&support-x25519mlkem768=true")
	if e != nil {
		t.Fatal(e)
	}
	p.Warnings = []string{"Параметры ссылки сохранены, но не применяются ядром: spx, support-x25519mlkem768"}
	s := NewStore(t.TempDir())
	if e = s.UpsertProfile(p); e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	(&App{store: s}).state(w, httptest.NewRequest("GET", "/api/state", nil))
	var state struct {
		Profiles []Profile `json:"profiles"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &state); e != nil {
		t.Fatal(e)
	}
	wtext := strings.Join(state.Profiles[0].Warnings, " ")
	if strings.Contains(wtext, "spx") || strings.Contains(wtext, "support-x25519mlkem768") {
		t.Fatal(wtext)
	}
	original, _ := s.GetProfile(p.ID)
	if !bytes.Contains([]byte(original.Warnings[0]), []byte("support-x25519")) {
		t.Fatal("state mutated disk")
	}
}

func TestHideOnlySpiderXWarning(t *testing.T) {
	for _, p := range []Profile{
		{Type: "vless", VLESS: &VLESSOptions{Security: "reality", Extra: map[string]string{"spx": "/", "other-unknown": "x"}}},
		{Type: "trojan", Trojan: &TrojanOptions{Security: "reality", Extra: map[string]string{"spx": "/", "other-unknown": "x"}}},
	} {
		w := strings.Join(profileWarnings(p), " ")
		if strings.Contains(w, "spx") || !strings.Contains(w, "other-unknown") {
			t.Fatalf("%s: %s", p.Type, w)
		}
	}
}
