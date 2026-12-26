package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerSyntax(t *testing.T) {
	for _, s := range []string{"example.com", "localhost", "vpn.local", "192.0.2.1", "2001:db8::1", "xn--e1afmkfd.xn--p1ai"} {
		if e := validServerHost(s); e != nil {
			t.Errorf("valid %s: %v", s, e)
		}
	}
	for _, s := range []string{"воалывола", "", " example.com", "https://example.com", "host:443", "256.2.2.1", "foo..bar", "a_b.com", "-abc.com", "example.com/path"} {
		if e := validServerHost(s); e == nil {
			t.Errorf("invalid %q accepted", s)
		}
	}
}
func TestServerValidationPerProfileType(t *testing.T) {
	profiles := []Profile{{Type: "vless", VLESS: &VLESSOptions{Server: "bad.invalid", Port: 443, UUID: "00000000-0000-4000-8000-000000000001"}}, {Type: "trojan", Trojan: &TrojanOptions{Server: "bad.invalid", Port: 443}}, {Type: "anytls", AnyTLS: &AnyTLSOptions{Server: "bad.invalid", Port: 443}}, {Type: "naive", Naive: &NaiveOptions{Server: "bad.invalid", Port: 443}}, {Type: "trusttunnel", TrustTunnel: &TrustTunnelOptions{Server: "bad.invalid", Port: 443}}, {Type: "hysteria2", Hysteria2: &Hysteria2Options{Server: "bad.invalid", Port: 443}}, {Type: "mieru", Mieru: &MieruOptions{Server: "bad.invalid"}}}
	for _, p := range profiles {
		switch p.Type {
		case "vless":
			p.VLESS.Server = "воалывола"
		case "trojan":
			p.Trojan.Server = "воалывола"
		case "anytls":
			p.AnyTLS.Server = "воалывола"
		case "naive":
			p.Naive.Server = "воалывола"
		case "trusttunnel":
			p.TrustTunnel.Server = "воалывола"
		case "hysteria2":
			p.Hysteria2.Server = "воалывола"
		case "mieru":
			p.Mieru.Server = "воалывола"
		}
		if validateProfileInput(p) == nil {
			t.Fatal(p.Type)
		}
	}
}
func TestImportRejectsInvalidServer(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	body, _ := json.Marshal(map[string]string{"link": "vless://00000000-0000-4000-8000-000000000001@воалывола:443?security=tls"})
	w := httptest.NewRecorder()
	a.importLink(w, httptest.NewRequest("POST", "/api/import", bytes.NewReader(body)))
	if !strings.Contains(w.Body.String(), "Server") || len(a.store.Profiles) != 0 {
		t.Fatalf("%s", w.Body.String())
	}
}
func TestNewProxyOptionsAndCore(t *testing.T) {
	p := Profile{ID: "n", Type: "naive", Name: "n", Naive: &NaiveOptions{Server: "127.0.0.1", Port: 443, QUIC: true, InsecureConcurrency: 3, QUICCongestionControl: "bbr", ExtraHeaders: map[string]string{"X-Test": "value"}}}
	out, e := buildOutbound(p)
	if e != nil {
		t.Fatal(e)
	}
	if out["insecure_concurrency"] != 3 || out["quic_congestion_control"] != "bbr" {
		t.Fatal(out)
	}
	h := false
	tt := Profile{ID: "t", Type: "trusttunnel", Name: "t", TrustTunnel: &TrustTunnelOptions{Server: "127.0.0.1", Port: 443, Username: "u", Password: "p", HealthCheck: &h, AntiDPI: true}}
	o, e := buildOutbound(tt)
	if e != nil {
		t.Fatal(e)
	}
	if o["health_check"] != false || o["tls"].(map[string]interface{})["fragment"] != true {
		t.Fatal(o)
	}
	tt.TrustTunnel.QUIC = true
	if _, e = buildOutbound(tt); e == nil {
		t.Fatal("ignored TLS fragment for QUIC")
	}
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		return
	}
	b, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{out, o}})
	file := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(file, b, 0600)
	if data, err := exec.Command(core, "check", "-c", file).CombinedOutput(); err != nil {
		t.Fatalf("core: %v %s", err, data)
	}
}
func TestValidateRealityAndCertificate(t *testing.T) {
	if validateRealityFields("bad", "zz") == nil {
		t.Fatal("invalid key accepted")
	}
	good := "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE"
	if err := validateRealityFields(good, "abcd"); err != nil {
		t.Fatal(err)
	}
	if validateRealityFields(good, "abc") == nil || validateRealityFields(good, "zz") == nil {
		t.Fatal("invalid short id accepted")
	}
	p := Profile{Type: "naive", Naive: &NaiveOptions{Server: "example.com", Port: 443, Certificate: "not a cert"}}
	if validateProfileInput(p) == nil {
		t.Fatal("invalid PEM accepted")
	}
	p.Naive.Certificate = ""
	p.Naive.ExtraHeaders = map[string]string{"Bad Header": "x"}
	if validateProfileInput(p) == nil {
		t.Fatal("invalid header accepted")
	}
}
