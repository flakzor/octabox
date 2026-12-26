package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMieruBindingsValidationAndActiveOutbound(t *testing.T) {
	o := &MieruOptions{Server: "example.com", Username: "user", Password: "pass", Bindings: []MieruBinding{{Protocol: "TCP", Port: "443"}, {Protocol: "UDP", Port: "2000-2010"}}, ActiveBinding: 1}
	if err := validateMieruBindings(o); err != nil {
		t.Fatal(err)
	}
	out, err := buildMieruOutbound(Profile{Name: "test", Mieru: o})
	if err != nil {
		t.Fatal(err)
	}
	if out["transport"] != "UDP" {
		t.Fatalf("transport: %#v", out)
	}
	if got := out["server_ports"].([]string); len(got) != 1 || got[0] != "2000-2010" {
		t.Fatalf("ports: %#v", out)
	}
	for _, bad := range []string{"0", "65536", "20-10", "1-65536", "abc", "1-2-3", ""} {
		o.Bindings[0].Port = bad
		if validateMieruBindings(o) == nil {
			t.Errorf("accepted port %q", bad)
		}
	}
	o.Bindings[0].Port = "443"
	o.Bindings[0].Protocol = "QUIC"
	if validateMieruBindings(o) == nil {
		t.Error("invalid protocol accepted")
	}
	o.Bindings[0].Protocol = "TCP"
	o.ActiveBinding = 2
	if validateMieruBindings(o) == nil {
		t.Error("invalid active index accepted")
	}
}

func TestMieruMultiPortAndLegacyCompatibility(t *testing.T) {
	p := Profile{ID: "multi", Name: "test", Mieru: &MieruOptions{Server: "example.com", Username: "u", Password: "p", Bindings: []MieruBinding{{Protocol: "TCP", Port: "80"}, {Protocol: "UDP", Port: "443"}, {Protocol: "UDP", Port: "2000-2010"}, {Protocol: "UDP", Port: "53"}}, ActiveBinding: 1}}
	legacy, err := buildMieruOutbound(p)
	if err != nil {
		t.Fatal(err)
	}
	if legacy["server_port"] != 443 || legacy["server_ports"] != nil {
		t.Fatalf("legacy changed: %#v", legacy)
	}
	p.Mieru.UseAllBindings = true
	out, err := buildMieruOutbound(p)
	if err != nil {
		t.Fatal(err)
	}
	if out["transport"] != "UDP" || out["server_port"] != 443 {
		t.Fatal(out)
	}
	ranges := out["server_ports"].([]string)
	if len(ranges) != 2 || ranges[0] != "2000-2010" || ranges[1] != "53-53" {
		t.Fatalf("ranges: %#v", ranges)
	}
	link, err := encodeMieru(&p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := parseMieru(link)
	if err != nil {
		t.Fatal(err)
	}
	out, err = buildMieruOutbound(*decoded)
	if err != nil || out["transport"] != "UDP" || out["server_port"] != 443 {
		t.Fatalf("roundtrip: %s %#v %v", link, out, err)
	}
}

func TestMieruImportStrictAndEscaping(t *testing.T) {
	link := "mierus://user%40name:p%3A%40ss@[2001:db8::1]?profile=default&port=443&port=2000-2010&port=80&protocol=UDP&protocol=UDP&protocol=TCP&mtu=1400&handshake-mode=HANDSHAKE_NO_WAIT&multiplexing=MULTIPLEXING_HIGH#%252F"
	p, err := parseMieru(link)
	if err != nil {
		t.Fatal(err)
	}
	o := p.Mieru
	if o.Server != "2001:db8::1" || o.Username != "user@name" || o.Password != "p:@ss" || p.Name != "%2F" || len(o.Bindings) != 3 || !o.UseAllBindings {
		t.Fatalf("%+v %q", o, p.Name)
	}
	out, err := buildMieruOutbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	if out["transport"] != "UDP" || out["server_port"] != 443 {
		t.Fatalf("%#v", out)
	}
	if out["server_ports"].([]string)[0] != "2000-2010" {
		t.Fatal(out)
	}
	for _, suffix := range []string{"&unexpected=x", "&mtu=1400&mtu=1350", "&bad=%zz"} {
		if _, err := parseMieru("mierus://user:pass@host?port=443&protocol=TCP" + suffix); err == nil {
			t.Fatalf("invalid query accepted: %s", suffix)
		}
	}
	if _, err := parseMieru("mierus://user:pass@host:444?port=443&protocol=TCP"); err == nil {
		t.Fatal("accepted conflicting URL authority port")
	}
	if _, err := parseMieru("mieru://not-supported"); err == nil {
		t.Fatal("standard config should not be silently imported")
	}
}

func TestMieruMultiplePortsCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("SINGBOX_TEST_CORE not set")
	}
	p, err := parseMieru("mierus://user:pass@127.0.0.1?port=6666&port=9998-9999&port=6489&protocol=UDP&protocol=UDP&protocol=UDP&profile=default")
	if err != nil {
		t.Fatal(err)
	}
	out, err := buildMieruOutbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{out}})
	f := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(f, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := exec.Command(core, "check", "-c", f).CombinedOutput(); err != nil {
		t.Fatalf("core rejected: %v %s", err, result)
	}
}
