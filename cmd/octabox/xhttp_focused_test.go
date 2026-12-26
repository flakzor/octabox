package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestXHTTPExtraDownloadAndTypes(t *testing.T) {
	o := &VLESSOptions{Extra: map[string]string{"xhttp_extra": `{"domainStrategy":"prefer_ipv4","trustedXForwardedFor":["127.0.0.1"],"congestionController":"bbr","cwnd":12,"download":{"server":"example.org","server_port":443,"path":"/down","tls":{"enabled":true}}}`}}
	m, err := xhttpTransportOptions(o)
	if err != nil {
		t.Fatal(err)
	}
	if m["domain_strategy"] != "prefer_ipv4" || m["cwnd"] != int64(12) {
		t.Fatalf("unexpected options: %#v", m)
	}
	d, ok := m["download"].(map[string]interface{})
	if !ok || d["path"] != "/down" || d["x_padding_bytes"] != "100-1000" {
		t.Fatalf("unexpected download: %#v", m["download"])
	}
}
func TestXHTTPRejectUnsupportedDownloadSettings(t *testing.T) {
	_, err := xhttpTransportOptions(&VLESSOptions{Extra: map[string]string{"xhttp_extra": `{"downloadSettings":{"address":"example.org"}}`}})
	if err == nil {
		t.Fatal("expected error")
	}
}
func TestXHTTPRejectInvalidFields(t *testing.T) {
	for _, input := range []string{`{"domainStrategy":"invalid"}`, `{"trustedXForwardedFor":[1]}`, `{"download":{"server_port":65536}}`} {
		_, err := xhttpTransportOptions(&VLESSOptions{Extra: map[string]string{"xhttp_extra": input}})
		if err == nil {
			t.Errorf("expected error for %s", input)
		}
	}
}

func TestXHTTPModeAndCoreCheck(t *testing.T) {
	p := Profile{ID: "x", Name: "x", VLESS: &VLESSOptions{Server: "example.org", Port: 443, UUID: "3179dce2-2ff9-413c-85b4-c1d53ed41668", Network: "xhttp", Mode: "stream-up", Extra: map[string]string{"xhttp_extra": `{"domainStrategy":"prefer_ipv4","download":{"server":"example.org","server_port":443,"path":"/down","tls":{"enabled":true,"server_name":"example.org"}}}`}}}
	out, err := buildVLESSOutbound(p)
	if err != nil {
		t.Fatal(err)
	}
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core != "" {
		data, err := json.Marshal(map[string]interface{}{"outbounds": []interface{}{out}})
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "config.json")
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(core, "check", "-c", file).CombinedOutput()
		if err != nil {
			t.Fatalf("sing-box check: %v: %s", err, output)
		}
	}
	p.VLESS.Mode = "stream-one"
	if _, err := buildVLESSOutbound(p); err == nil {
		t.Fatal("download with stream-one accepted")
	}
	p.VLESS.Mode = "invalid"
	if _, err := buildVLESSOutbound(p); err == nil {
		t.Fatal("invalid mode accepted")
	}
}

func TestXHTTPValidationAgainstCore(t *testing.T) {
	cases := []struct {
		mode, extra string
		valid       bool
	}{
		{"packet-up", `{"xmux":{"maxConcurrency":"16-32","maxConnections":0},"uplinkDataPlacement":"header"}`, true},
		{"auto", `{"uplinkDataPlacement":"header"}`, false},
		{"stream-up", `{"uplinkHTTPMethod":"GET"}`, false},
		{"packet-up", `{"xPaddingPlacement":"wrong"}`, false},
		{"packet-up", `{"serverMaxHeaderBytes":-1}`, false},
	}
	for _, c := range cases {
		p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.org", Port: 443, UUID: "3179dce2-2ff9-413c-85b4-c1d53ed41668", Network: "xhttp", Mode: c.mode, Extra: map[string]string{"xhttp_extra": c.extra}}}
		_, err := buildVLESSOutbound(p)
		if (err == nil) != c.valid {
			t.Errorf("%s %s: %v", c.mode, c.extra, err)
		}
	}
}
