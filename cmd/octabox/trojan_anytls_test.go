package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

func TestTrojanAnyTLSLinksAndCore(t *testing.T) {
	for _, link := range []string{"trojan://pass@example.com:443?type=ws&host=front.example&path=%2Fws&fp=chrome#Test", "trojan://pass@example.com:443?security=none&type=httpupgrade&host=front.example&path=%2Fup#Plain", "anytls://secret@example.com:443?sni=front.example&fp=firefox&idle_session_timeout=30s&min_idle_session=1#Any"} {
		p, e := parseAnyLink(link)
		if e != nil {
			t.Fatal(e)
		}
		p.ID = "test"
		out, e := buildOutbound(*p)
		if e != nil {
			t.Fatal(e)
		}
		encoded, e := encodeProfileLink(p)
		if e != nil {
			t.Fatal(e)
		}
		again, e := parseAnyLink(encoded)
		if e != nil {
			t.Fatal(e)
		}
		if p.Type != again.Type {
			t.Fatal(encoded)
		}
		if p.Trojan != nil && (p.Trojan.Security != again.Trojan.Security || p.Trojan.Host != again.Trojan.Host) {
			t.Fatalf("lost trojan fields %s %#v", encoded, again.Trojan)
		}
		if p.AnyTLS != nil && again.AnyTLS.IdleSessionTimeout != "30s" {
			t.Fatal(encoded)
		}
		if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
			cfg := map[string]interface{}{"log": map[string]interface{}{"disabled": true}, "outbounds": []interface{}{out}}
			raw, _ := json.Marshal(cfg)
			f, e := os.CreateTemp(t.TempDir(), "core-*.json")
			if e != nil {
				t.Fatal(e)
			}
			f.Write(raw)
			f.Close()
			cmd := exec.Command(core, "check", "-c", f.Name())
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%s: %v %s", link, e, b)
			}
		}
	}
}
