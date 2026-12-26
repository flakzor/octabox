package main

import (
	"strings"
	"testing"
)

func TestHysteria2GeckoLinkAndUnsupportedFingerprint(t *testing.T) {
	link := "hysteria2://auth@example.com:443?alpn=h3&fp=chrome&maxPacketSize=1112&minPacketSize=505&mport=20000-20010&obfs=gecko&obfs-password=example&security=tls&sni=#test"
	p, err := parseHysteria2(link)
	if err != nil {
		t.Fatal(err)
	}
	o := p.Hysteria2
	if o.Fingerprint != "chrome" || o.GeckoMinPacketSize != 505 || o.GeckoMaxPacketSize != 1112 || o.Ports != "20000-20010" || o.SNI != "" {
		t.Fatalf("options: %+v", o)
	}
	out, err := buildHysteria2Outbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	obfs := out["obfs"].(map[string]interface{})
	if obfs["min_packet_size"] != 505 || obfs["max_packet_size"] != 1112 {
		t.Fatal(obfs)
	}
	if _, ok := out["tls"].(map[string]interface{})["utls"]; ok {
		t.Fatal("uTLS is unsupported for Hysteria2 QUIC")
	}
	if !strings.Contains(strings.Join(profileWarnings(*p), " "), "не применяется") {
		t.Fatal("missing visible warning")
	}
	exported, err := encodeHysteria2(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseHysteria2(exported)
	if err != nil {
		t.Fatal(err)
	}
	if again.Hysteria2.Fingerprint != "chrome" || again.Hysteria2.GeckoMinPacketSize != 505 || again.Hysteria2.GeckoMaxPacketSize != 1112 {
		t.Fatal("round-trip lost fields")
	}
	for _, q := range []string{"obfs=gecko&minPacketSize=-1", "obfs=gecko&minPacketSize=900&maxPacketSize=500", "obfs=salamander&minPacketSize=505", "obfs=gecko&minPacketSize=3&min_packet_size=4", "fp=chrome&fingerprint=firefox"} {
		if _, err := parseHysteria2("hy2://a@example.com?" + q); err == nil {
			t.Fatalf("accepted %q", q)
		}
	}
}
