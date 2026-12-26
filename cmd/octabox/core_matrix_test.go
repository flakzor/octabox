package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAuditMatrix(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("SINGBOX_TEST_CORE not set")
	}
	u := "00000000-0000-4000-8000-000000000001"
	list := []Profile{}
	for _, netw := range []string{"tcp", "ws", "grpc", "http", "h2", "httpupgrade", "xhttp", "mkcp"} {
		for _, typ := range []string{"vless", "trojan"} {
			p := Profile{ID: typ + netw, Name: typ + netw, Type: typ, Enabled: true}
			if typ == "vless" {
				p.VLESS = &VLESSOptions{Server: "example.com", Port: 443, UUID: u, Security: "tls", SNI: "example.com", Network: netw, Host: "front.example", Path: "/test", ServiceName: "service", Mode: "auto", Extra: map[string]string{}}
			} else {
				p.Trojan = &TrojanOptions{Server: "example.com", Port: 443, Password: "secret", Security: "tls", SNI: "example.com", Network: netw, Host: "front.example", Path: "/test", ServiceName: "service", Mode: "auto", Extra: map[string]string{}}
			}
			list = append(list, p)
		}
	}
	list = append(list, Profile{ID: "anytls", Name: "anytls", Type: "anytls", Enabled: true, AnyTLS: &AnyTLSOptions{Server: "example.com", Port: 443, Password: "secret", SNI: "example.com", IdleSessionCheckInterval: "10s", IdleSessionTimeout: "30s", MinIdleSession: 1}}, Profile{ID: "hysteria2", Name: "hy2", Type: "hysteria2", Enabled: true, Hysteria2: &Hysteria2Options{Server: "example.com", Port: 443, Password: "secret", SNI: "example.com", Ports: "1000-1002,443", HopInterval: "30s", Obfs: "gecko", ObfsPass: "secret", BBRProfile: "conservative"}}, Profile{ID: "tuic", Name: "tuic", Type: "tuic", Enabled: true, TUIC: &TUICOptions{Server: "example.com", Port: 443, UUID: u, Password: "secret", SNI: "example.com", UDPRelayMode: "native", CongestionControl: "bbr", IdleTimeout: "30s", Heartbeat: "10s"}}, Profile{ID: "mieru", Name: "mieru", Type: "mieru", Enabled: true, Mieru: &MieruOptions{Server: "example.com", Username: "test", Password: "secret", Bindings: []MieruBinding{{Port: "443", Protocol: "TCP"}, {Port: "444-445", Protocol: "TCP"}}, UseAllBindings: true, MTU: 1280, Multiplexing: "MULTIPLEXING_OFF", HandshakeMode: "HANDSHAKE_STANDARD"}}, Profile{ID: "naive", Name: "naive", Type: "naive", Enabled: true, Naive: &NaiveOptions{Server: "example.com", Port: 443, Username: "test", Password: "secret", SNI: "example.com", QUIC: true, QUICCongestionControl: "bbr2", UDPOverTCP: true}}, Profile{ID: "trust", Name: "trust", Type: "trusttunnel", Enabled: true, TrustTunnel: &TrustTunnelOptions{Server: "example.com", Port: 443, Username: "test", Password: "secret", SNI: "example.com", QUIC: true, CongestionController: "bbr"}})
	for _, p := range list {
		t.Run(p.Name, func(t *testing.T) {
			s := DefaultSettings()
			s.Inbounds = []ManagedInbound{{ID: "i", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Target: p.ID}}
			c, e := buildConfig(s, []Profile{p})
			if e != nil {
				t.Fatal(e)
			}
			raw, _ := json.Marshal(c)
			f := filepath.Join(t.TempDir(), "config.json")
			os.WriteFile(f, raw, 0600)
			b, e := exec.Command(core, "check", "-c", f).CombinedOutput()
			if e != nil {
				t.Fatalf("%v: %s", e, b)
			}
			fmt.Printf("PASS core check: %s\n", p.Name)
		})
	}
}
