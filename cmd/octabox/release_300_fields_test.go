package main

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestXHTTPUnknownRejected300(t *testing.T) {
	for _, raw := range []string{`{"typo":1}`, `{"xmux":{"typo":1}}`, `{"download":{"server":"x","typo":1}}`, `{"no_grpc_header":true,"noGRPCHeader":false}`} {
		_, err := xhttpTransportOptions(&VLESSOptions{Extra: map[string]string{"xhttp_extra": raw}})
		if err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	_, err := xhttpTransportOptions(&VLESSOptions{Extra: map[string]string{"xhttp_extra": `{"download":{"server":"example.com","server_port":443,"tls":{"enabled":true},"detour":"direct"}}`}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNewTrustTunnelOptions300(t *testing.T) {
	p := Profile{Name: "tt", Type: "trusttunnel", TrustTunnel: &TrustTunnelOptions{Server: "example.org", Port: 443, Username: "u", Password: "p", QUIC: true, CWND: 32, DisablePathMTUDiscovery: true, CongestionController: "bbr", MultiplexEnabled: true, MultiplexMaxConnections: 8, MultiplexMinStreams: 5}}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var round Profile
	if err = json.Unmarshal(data, &round); err != nil {
		t.Fatal(err)
	}
	out, err := buildOutbound(round)
	if err != nil {
		t.Fatal(err)
	}
	if out["cwnd"] != 32 || out["disable_path_mtu_discovery"] != true || out["multiplex"].(map[string]interface{})["max_connections"] != 8 {
		t.Fatalf("%v", out)
	}
	checkOutbound300(t, out)
	round.TrustTunnel.QUIC = false
	out, err = buildOutbound(round)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["cwnd"]; ok {
		t.Fatal("cwnd leaked into non-QUIC")
	}
	if _, ok := out["disable_path_mtu_discovery"]; ok {
		t.Fatal("MTU leaked into non-QUIC")
	}
	round.TrustTunnel.CWND = -1
	if _, err = buildOutbound(round); err == nil {
		t.Fatal("negative CWND accepted")
	}
}
func TestMKCPHeaders300(t *testing.T) {
	for _, h := range []string{"none", "srtp", "utp", "wechat-video", "dtls", "wireguard"} {
		u := "vless://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&headerType=" + h
		p, err := parseVLESS(u)
		if err != nil {
			t.Fatal(err)
		}
		if p.VLESS.Extra["kcp_header_type"] != h {
			t.Fatal(p.VLESS.Extra)
		}
		out, err := buildOutbound(*p)
		if err != nil {
			t.Fatal(h, err)
		}
		tr := out["transport"].(map[string]interface{})
		if h != "none" && tr["header_type"] != h {
			t.Fatal(tr)
		}
		checkOutbound300(t, out)
		link, err := encodeVLESS(p)
		if err != nil {
			t.Fatal(err)
		}
		parsed, _ := url.Parse(link)
		if parsed.Query().Get("headerType") != h {
			t.Fatal(link)
		}
	}
}
func checkOutbound300(t *testing.T, out map[string]interface{}) {
	t.Helper()
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		return
	}
	data, _ := json.Marshal(map[string]interface{}{"outbounds": []interface{}{out}})
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := exec.Command(core, "check", "-c", path).CombinedOutput()
	if err != nil {
		t.Fatalf("core check %s: %s %v", strings.TrimSpace(string(data)), result, err)
	}
}
