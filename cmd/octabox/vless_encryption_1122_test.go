package main

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestVLESSEncryption1122(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	ml := base64.RawURLEncoding.EncodeToString(make([]byte, 1184))
	p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "b831381d-6324-4d53-ad4f-8cda48b30811", Extra: map[string]string{}}}
	for _, s := range []string{"", "none", "mlkem768x25519plus.native.0rtt." + key, "mlkem768x25519plus.native.1rtt." + ml, "mlkem768x25519plus.xorpub.1rtt.1-2-3." + key, "mlkem768x25519plus.random.0rtt." + key + "." + ml} {
		p.VLESS.Extra["encryption"] = s
		out, err := buildVLESSOutbound(p)
		if err != nil {
			t.Fatalf("valid: %v", err)
		}
		if s != "" && s != "none" && out["encryption"] != s {
			t.Fatal("not emitted")
		}
		if (s == "" || s == "none") && out["encryption"] != nil {
			t.Fatal("unexpected encryption")
		}
		link, err := encodeVLESS(&p)
		if err != nil {
			t.Fatal(err)
		}
		q, err := parseVLESS(link)
		if err != nil || q.VLESS.Extra["encryption"] != s {
			t.Fatal("roundtrip", err)
		}
	}
	for _, s := range []string{"mlkem768x25519plus.native", "unsupported.native.0rtt." + key, "mlkem768x25519plus.foo.0rtt." + key, "mlkem768x25519plus.native.2rtt." + key, "mlkem768x25519plus.native.0rtt.notakey", "mlkem768x25519plus.native.0rtt.1-2-3", "mlkem768x25519plus.native.0rtt." + key + ".1-2-3"} {
		p.VLESS.Extra["encryption"] = s
		_, err := buildVLESSOutbound(p)
		if err == nil || strings.Contains(err.Error(), s) {
			t.Fatal("invalid or leaked", err)
		}
	}
	s := "mlkem768x25519plus.native.1rtt." + key
	q, err := parseVLESS("vless://b831381d-6324-4d53-ad4f-8cda48b30811@example.com:443?encryption=" + url.QueryEscape(s))
	if err != nil || q.VLESS.Extra["encryption"] != s {
		t.Fatal(err)
	}
	if warnings := profileWarnings(*q); len(warnings) != 0 {
		t.Fatal("valid encryption incorrectly warned:", warnings)
	}
	out, err := buildVLESSOutbound(*q)
	if err != nil || out["encryption"] != s {
		t.Fatal(out, err)
	}
}

// Opt-in end-to-end fixture: build the actual panel outbound from an imported URL.
func TestEmitEncryptionE2E(t *testing.T) {
	path := os.Getenv("SBX_E2E_OUT")
	if path == "" {
		t.Skip("e2e fixture not requested")
	}
	link := os.Getenv("SBX_E2E_LINK")
	p, err := parseVLESS(link)
	if err != nil {
		t.Fatal(err)
	}
	out, err := buildVLESSOutbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	out["tag"] = "v"
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
