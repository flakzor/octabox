package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func hy2TestProfile() Profile {
	return Profile{ID: "hy2", Name: "hy2", Type: "hysteria2", Enabled: true, Hysteria2: &Hysteria2Options{Server: "127.0.0.1", Port: 443, Password: "example", SNI: "example.com"}}
}
func TestHysteria2OptionsAndValidation(t *testing.T) {
	p := hy2TestProfile()
	o := p.Hysteria2
	o.Ports = "1000-2000,3000:3005,443"
	o.HopInterval = "30s"
	o.BBRProfile = "aggressive"
	o.Obfs = "gecko"
	o.ObfsPass = "secret"
	o.GeckoMinPacketSize = 600
	o.GeckoMaxPacketSize = 1300
	out, err := buildHysteria2Outbound(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out["server_ports"], []string{"1000:2000", "3000:3005", "443:443"}) {
		t.Fatalf("ports %#v", out["server_ports"])
	}
	if out["bbr_profile"] != "aggressive" {
		t.Fatal(out)
	}
	obfs := out["obfs"].(map[string]interface{})
	if obfs["min_packet_size"] != 600 || obfs["max_packet_size"] != 1300 {
		t.Fatal(obfs)
	}
	o.GeckoMinPacketSize = 1800
	o.GeckoMaxPacketSize = 0
	if _, err = buildHysteria2Outbound(p); err == nil {
		t.Fatal("invalid gecko bounds accepted")
	}
	o.GeckoMinPacketSize = 0
	o.GeckoMaxPacketSize = 0
	o.ObfsPass = ""
	if _, err = buildHysteria2Outbound(p); err == nil {
		t.Fatal("missing obfs password accepted")
	}
	o.Obfs = ""
	o.Ports = "2000-1000"
	if _, err = buildHysteria2Outbound(p); err == nil {
		t.Fatal("invalid port range accepted")
	}
}
func TestHysteria2CoreConfig(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("SINGBOX_TEST_CORE not set")
	}
	p := hy2TestProfile()
	p.Hysteria2.Ports = "1000-1002,443"
	p.Hysteria2.HopInterval = "30s"
	p.Hysteria2.BBRProfile = "conservative"
	p.Hysteria2.Obfs = "gecko"
	p.Hysteria2.ObfsPass = "example"
	p.Hysteria2.GeckoMinPacketSize = 600
	p.Hysteria2.GeckoMaxPacketSize = 1300
	o, err := buildHysteria2Outbound(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{o}})
	f := filepath.Join(t.TempDir(), "config.json")
	if err = os.WriteFile(f, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(core, "check", "-c", f).CombinedOutput(); err != nil {
		t.Fatalf("core rejected config: %s (%v)", out, err)
	}
}

func TestHysteria2URIImport(t *testing.T) {
	tests := []struct {
		link, server, ports, password, name string
		port                                int
	}{
		{"hysteria2://letmein@example.com:123,5000-6000/?insecure=1&obfs=salamander&obfs-password=gawrgura&sni=real.example.com#cool-server", "example.com", "123,5000-6000", "letmein", "cool-server", 443},
		{"hy2://user%3Apass%40word@[2001:db8::1]:1234,5000-5002?sni=example.org#%D0%A2%D0%B5%D1%81%D1%82", "2001:db8::1", "1234,5000-5002", "user:pass@word", "Тест", 443},
		{"hy2://user:pass%40word@domain.example?sni=x#%252F", "domain.example", "", "user:pass@word", "%2F", 443},
		{"hy2://secret@domain.example:8443?mport=1000-2000%2C443", "domain.example", "1000-2000,443", "secret", "hysteria2-domain.example", 8443},
	}
	for _, v := range tests {
		p, err := parseHysteria2(v.link)
		if err != nil {
			t.Fatal(err)
		}
		o := p.Hysteria2
		if o.Server != v.server || o.Ports != v.ports || o.Port != v.port || o.Password != v.password || p.Name != v.name {
			t.Fatalf("got %+v name=%q", o, p.Name)
		}
		if _, err := buildHysteria2Outbound(*p); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"pinSHA256=deadbeef", "ech=abcd", "upmbps=abc", "insecure=sometimes", "sni=a&peer=b", "mport=2000-1000", "foo=bar"} {
		if _, err := parseHysteria2("hy2://pass@host.example?" + q); err == nil {
			t.Fatalf("accepted invalid or unsupported %q", q)
		}
	}
	if _, err := parseHysteria2("hy2://pass@host.example:123,5000-6000?mport=1-2"); err == nil {
		t.Fatal("conflicting ports accepted")
	}
}

func TestHysteria2URIExplicitTLSAndEmptySNI(t *testing.T) {
	link := "hysteria2://test-auth@example.com:8443?alpn=h3&obfs=salamander&obfs-password=test-obfs&security=tls&sni=#example"
	p, err := parseHysteria2(link)
	if err != nil {
		t.Fatal(err)
	}
	o := p.Hysteria2
	if o.Server != "example.com" || o.Port != 8443 || o.Password != "test-auth" || o.ALPN != "h3" || o.Obfs != "salamander" || o.ObfsPass != "test-obfs" || o.SNI != "" || o.Insecure {
		t.Fatalf("fields: %+v", o)
	}
	out, err := buildHysteria2Outbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	tls := out["tls"].(map[string]interface{})
	if tls["enabled"] != true || tls["insecure"] != nil || tls["server_name"] != nil {
		t.Fatalf("TLS: %#v", tls)
	}
	obfs := out["obfs"].(map[string]interface{})
	if obfs["type"] != "salamander" || obfs["password"] != "test-obfs" {
		t.Fatal(obfs)
	}
	link2, err := encodeHysteria2(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseHysteria2(link2)
	if err != nil {
		t.Fatal(err)
	}
	if again.Hysteria2.ALPN != "h3" || again.Hysteria2.ObfsPass != "test-obfs" {
		t.Fatal(again)
	}
	for _, q := range []string{"security=none", "security=reality", "security=", "security=tls&security=none"} {
		if _, err := parseHysteria2("hy2://test@example.com?" + q); err == nil {
			t.Fatalf("accepted %s", q)
		}
	}
}
