package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTUICLinkImportAndRoundTrip(t *testing.T) {
	link := "tuic://00000000-0000-4000-8000-000000000001:my%3Asecret%40x@[2001:db8::1]:8443?congestion_control=bbr&alpn=h3%2Cspdy%2F3.1&sni=example.com&udp_relay_mode=quic&allow_insecure=1&zero_rtt_handshake=1&heartbeat=10s&idle_timeout=15s#%D0%A2%D0%B5%D1%81%D1%82"
	p, err := parseAnyLink(link)
	if err != nil {
		t.Fatal(err)
	}
	o := p.TUIC
	if p.Name != "Тест" || o.Server != "2001:db8::1" || o.Port != 8443 || o.Password != "my:secret@x" || o.CongestionControl != "bbr" || o.UDPRelayMode != "quic" || !o.Insecure || !o.ZeroRTTHandshake || o.ALPN != "h3,spdy/3.1" {
		t.Fatalf("%+v", o)
	}
	out, err := buildOutbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	if out["zero_rtt_handshake"] != true || out["udp_relay_mode"] != "quic" || out["idle_timeout"] != "15s" {
		t.Fatal(out)
	}
	encoded, err := encodeProfileLink(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseTUIC(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.TUIC, o) {
		t.Fatalf("roundtrip %#v %#v", o, again.TUIC)
	}
}
func TestTUICRejectInvalid(t *testing.T) {
	prefix := "tuic://00000000-0000-4000-8000-000000000001:secret@example.com:443?"
	for _, q := range []string{"udp_relay_mode=bogus", "congestion_control=reno", "allow_insecure=maybe", "auth_timeout=3s", "max_udp_relay_packet_size=1500", "insecure=1&allow_insecure=0", "alpn=h3%2C", "heartbeat=-1s", "idle_timeout=abc", "zero_rtt_handshake=yes"} {
		if _, err := parseTUIC(prefix + q); err == nil {
			t.Errorf("accepted %s", q)
		}
	}
	for _, l := range []string{"tuic://token@example.com:443", "tuic://bad:secret@example.com:443", "tuic://00000000-0000-4000-8000-000000000001:p@воалывола:443"} {
		if _, err := parseTUIC(l); err == nil {
			t.Errorf("accepted %s", l)
		}
	}
}
func TestTUICCoreConfig(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("core not available")
	}
	p, e := parseTUIC("tuic://00000000-0000-4000-8000-000000000001:secret@127.0.0.1:443?alpn=h3&sni=localhost&congestion_control=bbr&udp_relay_mode=native&zero_rtt_handshake=1&heartbeat=10s&idle_timeout=15s#test")
	if e != nil {
		t.Fatal(e)
	}
	out, e := buildOutbound(*p)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{out}})
	file := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(file, data, 0600)
	if result, err := exec.Command(core, "check", "-c", file).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, result)
	}
	if strings.Contains(string(data), "auth_timeout") {
		t.Fatal("server-only option leaked")
	}
}
