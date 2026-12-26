package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestVLESSRoundTrip(t *testing.T) {
	link := "vless://b831381d-6324-4d53-ad4f-8cda48b30811@example.com:443?security=reality&sni=www.microsoft.com&fp=chrome&pbk=AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE&sid=abcd&type=ws&host=cdn.example.com&path=%2Fws#VLESS-Test"
	p, err := parseVLESS(link)
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != "vless" || p.VLESS.Server != "example.com" || p.VLESS.Port != 443 || p.VLESS.Network != "ws" || p.VLESS.Security != "reality" {
		t.Fatalf("unexpected parse: %+v", p)
	}
	if p.VLESS.Host != "cdn.example.com" || p.VLESS.Path != "/ws" {
		t.Fatalf("transport not parsed: %+v", p.VLESS)
	}
	out, err := encodeVLESS(p)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := parseVLESS(out)
	if err != nil {
		t.Fatal(err)
	}
	if p2.VLESS.PublicKey != p.VLESS.PublicKey || p2.VLESS.Host != p.VLESS.Host || p2.VLESS.Path != p.VLESS.Path || p2.VLESS.Security != p.VLESS.Security {
		t.Fatalf("round trip mismatch:\n%+v\n%+v", p.VLESS, p2.VLESS)
	}
}

func TestHysteria2RoundTrip(t *testing.T) {
	link := "hysteria2://secretpass@hy2.example.com:443?sni=hy2.example.com&obfs=salamander&obfs-password=obfspass&upmbps=100&downmbps=200#HY2-Test"
	p, err := parseHysteria2(link)
	if err != nil {
		t.Fatal(err)
	}
	if p.Hysteria2.Password != "secretpass" || p.Hysteria2.Obfs != "salamander" || p.Hysteria2.UpMbps != 100 {
		t.Fatalf("unexpected parse: %+v", p.Hysteria2)
	}
	out, err := encodeHysteria2(p)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := parseHysteria2(out)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Hysteria2.DownMbps != 200 || p2.Hysteria2.ObfsPass != "obfspass" {
		t.Fatalf("round trip mismatch: %+v", p2.Hysteria2)
	}
}

func TestMieruOfficialSimpleLink(t *testing.T) {
	link := "mierus://baozi:manlianpenfen@1.2.3.4?handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=6666&port=9998-9999&port=6489&port=4896&profile=default&protocol=TCP&protocol=TCP&protocol=UDP&protocol=UDP&traffic-pattern=CCoQARoECAEQCiIYCAMQASoIMDAwMTAyMDMqCDA0MDUwNjA3"
	p, err := parseMieru(link)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Mieru.Bindings) != 4 {
		t.Fatalf("expected 4 bindings, got %d", len(p.Mieru.Bindings))
	}
	want := []MieruBinding{{"6666", "TCP"}, {"9998-9999", "TCP"}, {"6489", "UDP"}, {"4896", "UDP"}}
	for i := range want {
		if p.Mieru.Bindings[i] != want[i] {
			t.Fatalf("binding %d: got %+v want %+v", i, p.Mieru.Bindings[i], want[i])
		}
	}
	out, err := encodeMieru(p)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := parseMieru(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(p2.Mieru.Bindings) != 4 || p2.Mieru.Bindings[1] != want[1] || p2.Mieru.TrafficPattern != p.Mieru.TrafficPattern {
		t.Fatalf("round trip mismatch: %+v", p2.Mieru)
	}
}

func TestNaiveLinks(t *testing.T) {
	for _, link := range []string{
		"naive+https://user:pass@naive.example.com:443?peer=cdn.example.com&extra-headers=%7B%22X-Test%22%3A%22yes%22%7D&padding=1#Naive-H2",
		"naive+quic://user:pass@naive.example.com:443?sni=naive.example.com#Naive-H3",
	} {
		p, err := parseNaive(link)
		if err != nil {
			t.Fatal(err)
		}
		if p.Naive.Server != "naive.example.com" || p.Naive.Username != "user" || p.Naive.Password != "pass" {
			t.Fatalf("unexpected parse: %+v", p.Naive)
		}
		out, err := encodeNaive(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseNaive(out); err != nil {
			t.Fatal(err)
		}
	}
	p, err := parseNaive("naive+https://user:pass@naive.example.com:443?extra-headers=%7B%22X-Test%22%3A%22yes%22%7D")
	if err != nil {
		t.Fatal(err)
	}
	if p.Naive.ExtraHeaders["X-Test"] != "yes" {
		t.Fatalf("extra headers not parsed: %+v", p.Naive.ExtraHeaders)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("user:p@ss@naive.example.com:443"))
	p, err = parseNaive("http2://" + encoded + "#S-UI")
	if err != nil {
		t.Fatal(err)
	}
	if p.Naive.Server != "naive.example.com" || p.Naive.Username != "user" || p.Naive.Password != "p@ss" || p.Name != "S-UI" {
		t.Fatalf("base64 naive parse: %+v", p)
	}
}

// This link was produced by the official TrustTunnel script:
// python3 scripts/config_to_deeplink.py tt-simple.toml
const officialTT = "tt://?AAECAQ92cG4uZXhhbXBsZS5jb20FBXVzZXIxBglwQHNzOndvcmQCCzEuMi4zLjQ6NDQzBwEBCQECDAlUVCBTaW1wbGU"

func TestTrustTunnelOfficialLink(t *testing.T) {
	p, err := parseTrustTunnel(officialTT)
	if err != nil {
		t.Fatal(err)
	}
	if p.TrustTunnel.Server != "1.2.3.4" || p.TrustTunnel.Port != 443 || p.TrustTunnel.Username != "user1" || p.TrustTunnel.Password != "p@ss:word" || !p.TrustTunnel.QUIC || !p.TrustTunnel.Insecure || p.TrustTunnel.SNI != "vpn.example.com" {
		t.Fatalf("unexpected parse: %+v", p.TrustTunnel)
	}
	out, err := encodeTrustTunnel(p)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := parseTrustTunnel(out)
	if err != nil {
		t.Fatal(err)
	}
	if p2.TrustTunnel.Server != p.TrustTunnel.Server || p2.TrustTunnel.Password != p.TrustTunnel.Password || p2.TrustTunnel.QUIC != p.TrustTunnel.QUIC || p2.Name != p.Name {
		t.Fatalf("round trip mismatch:\n%+v\n%+v", p.TrustTunnel, p2.TrustTunnel)
	}
}

func TestBuildConfigAllProtocols(t *testing.T) {
	profiles := []Profile{
		{ID: "vless1", Name: "v", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "v.example.com", Port: 443, UUID: "b831381d-6324-4d53-ad4f-8cda48b30811", Network: "tcp", Security: "tls", SNI: "v.example.com"}},
		{ID: "hy21", Name: "h", Type: "hysteria2", Enabled: true, Hysteria2: &Hysteria2Options{Server: "h.example.com", Port: 443, Password: "secret", SNI: "h.example.com"}},
		{ID: "mieru1", Name: "m", Type: "mieru", Enabled: true, Mieru: &MieruOptions{Server: "m.example.com", Username: "u", Password: "p", Bindings: []MieruBinding{{Port: "2012", Protocol: "TCP"}}}},
		{ID: "naive1", Name: "n", Type: "naive", Enabled: true, Naive: &NaiveOptions{Server: "n.example.com", Port: 443, Username: "u", Password: "p", SNI: "n.example.com"}},
		{ID: "tt1", Name: "t", Type: "trusttunnel", Enabled: true, TrustTunnel: &TrustTunnelOptions{Server: "t.example.com", Port: 443, Username: "u", Password: "p", SNI: "t.example.com", HasIPv6: true}},
	}
	settings := DefaultSettings()
	settings.Socks.Target = "vless1"
	settings.Tun.Target = "tt1"
	settings.Tun.AutoRoute = true
	settings.Tun.AutoRedirect = true
	config, err := buildConfig(settings, profiles)
	if err != nil {
		t.Fatal(err)
	}
	outbounds := config["outbounds"].([]interface{})
	if len(outbounds) != 3 {
		t.Fatalf("expected direct + 2 referenced profiles, got %d", len(outbounds))
	}
	rules := config["route"].(map[string]interface{})["rules"].([]interface{})
	var sawSocks, sawTun, sawSniff bool
	for _, raw := range rules {
		rule := raw.(map[string]interface{})
		switch rule["action"] {
		case "route":
			switch rule["outbound"] {
			case "profile-vless1":
				sawSocks = true
			case "profile-tt1":
				sawTun = true
			}
		case "sniff":
			sawSniff = true
		}
	}
	if !sawSocks || !sawTun || !sawSniff {
		t.Fatalf("missing mapping rules: socks=%v tun=%v sniff=%v\n%s", sawSocks, sawTun, sawSniff, mustJSON(config))
	}
	tun := config["inbounds"].([]interface{})[1].(map[string]interface{})
	if tun["type"] != "tun" || tun["auto_route"] != true || tun["auto_redirect"] != true {
		t.Fatalf("tun options: %s", mustJSON(tun))
	}
	for _, p := range profiles {
		if _, err := buildOutbound(p); err != nil {
			t.Fatalf("%s: %v", p.Type, err)
		}
	}
}

func TestParseAnyLink(t *testing.T) {
	cases := map[string]string{
		"vless://uuid@host:443":                                 "vless",
		"hy2://pass@host:443":                                   "hysteria2",
		"hysteria2://pass@host:443":                             "hysteria2",
		"mierus://u:p@host?profile=default&port=1&protocol=TCP": "mieru",
		"naive+https://u:p@host":                                "naive",
		"naive+quic://u:p@host":                                 "naive",
		"http2://dTpwQGhvc3Q6NDQz":                              "naive",
		officialTT:                                              "trusttunnel",
	}
	for link, want := range cases {
		p, err := parseAnyLink(link)
		if err != nil {
			t.Errorf("%s: %v", link, err)
			continue
		}
		if p.Type != want {
			t.Errorf("%s: got %s want %s", link, p.Type, want)
		}
	}
	if _, err := parseAnyLink("ss://abc"); err == nil || !strings.Contains(err.Error(), "неизвестная") {
		t.Fatalf("expected unsupported scheme error, got %v", err)
	}
}

func mustJSON(v interface{}) string {
	data, _ := json.Marshal(v)
	return string(data)
}
