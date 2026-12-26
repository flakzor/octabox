package main

import (
	"strings"
	"testing"
)

func TestVLESSRealityRequiresUTLS(t *testing.T) {
	p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "b831381d-6324-4d53-ad4f-8cda48b30811", Security: "reality", PublicKey: "key"}}
	if _, err := buildVLESSOutbound(p); err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("expected fingerprint error, got %v", err)
	}
	p.VLESS.Fingerprint = "chrome"
	out, err := buildVLESSOutbound(p)
	if err != nil {
		t.Fatal(err)
	}
	tls := out["tls"].(map[string]interface{})
	if tls["utls"].(map[string]interface{})["fingerprint"] != "chrome" {
		t.Fatal("missing fingerprint")
	}
	p.VLESS.Security = "none"
	out, err = buildVLESSOutbound(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["tls"]; ok {
		t.Fatal("TLS was not disabled")
	}
}
func TestVLESSUnsupportedEncryptionRejected(t *testing.T) {
	p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "b831381d-6324-4d53-ad4f-8cda48b30811", Extra: map[string]string{"encryption": "mlkem768x25519plus.native"}}}
	if _, err := buildVLESSOutbound(p); err == nil {
		t.Fatal("unsupported encryption silently ignored")
	}
	p.VLESS.Extra["encryption"] = "none"
	if _, err := buildVLESSOutbound(p); err != nil {
		t.Fatal(err)
	}
}

func TestImportVLESSFields(t *testing.T) {
	const prefix = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@proxy.example:443?"
	tests := []struct {
		query string
		check func(*VLESSOptions) bool
	}{
		{"type=tcp&security=reality&sni=www.example.com&fp=chrome&pbk=key&sid=abcd&flow=xtls-rprx-vision", func(v *VLESSOptions) bool {
			return v.Network == "tcp" && v.Security == "reality" && v.SNI == "www.example.com" && v.Fingerprint == "chrome" && v.PublicKey == "key" && v.ShortID == "abcd" && v.Flow == "xtls-rprx-vision"
		}},
		{"type=ws&security=tls&host=cdn.example&path=%2Fsocket%3Fa%3D1&alpn=h2%2Chttp%2F1.1&allowInsecure=1", func(v *VLESSOptions) bool {
			return v.Network == "ws" && v.Host == "cdn.example" && v.Path == "/socket?a=1" && v.SNI == "proxy.example" && v.ALPN == "h2,http/1.1" && v.Insecure
		}},
		{"type=grpc&security=tls&serviceName=my-service", func(v *VLESSOptions) bool { return v.Network == "grpc" && v.ServiceName == "my-service" }},
		{"type=xhttp&security=tls&host=cdn.example&path=%2Fapi&mode=stream-up", func(v *VLESSOptions) bool {
			return v.Network == "xhttp" && v.Host == "cdn.example" && v.Path == "/api" && v.Mode == "stream-up" && v.ALPN == "h2,http/1.1"
		}},
	}
	for _, tt := range tests {
		p, err := parseVLESS(prefix + tt.query + "#test")
		if err != nil {
			t.Fatal(err)
		}
		if p.VLESS.Server != "proxy.example" || p.VLESS.Port != 443 || !tt.check(p.VLESS) {
			t.Errorf("%s: %+v", tt.query, p.VLESS)
		}
	}
}
