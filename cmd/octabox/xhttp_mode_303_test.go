package main

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

func TestXHTTPModeExtraImport303(t *testing.T) {
	for _, scheme := range []string{"vless", "trojan"} {
		for _, encoding := range []string{"json", "base64"} {
			data := `{"mode":"stream-up","xPaddingBytes":"100-1000"}`
			if encoding == "base64" {
				data = base64.RawURLEncoding.EncodeToString([]byte(data))
			}
			link := scheme + "://00000000-0000-4000-8000-000000000001@example.org:443?type=xhttp&security=none&extra=" + url.QueryEscape(data)
			var p *Profile
			var err error
			if scheme == "trojan" {
				p, err = parseTrojan(link)
			} else {
				p, err = parseVLESS(link)
			}
			if err != nil {
				t.Fatal(scheme, encoding, err)
			}
			var o *VLESSOptions
			if p.VLESS != nil {
				o = p.VLESS
			} else {
				o = p.Trojan.asVLESS()
			}
			if o.Mode != "stream-up" || strings.Contains(o.Extra["xhttp_extra"], `"mode"`) {
				t.Fatalf("%+v", o)
			}
			out, err := buildOutbound(*p)
			if err != nil {
				t.Fatal(err)
			}
			tr := out["transport"].(map[string]interface{})
			if tr["mode"] != "stream-up" {
				t.Fatal(tr)
			}
			checkOutbound300(t, out)
			var saved string
			if scheme == "trojan" {
				saved, err = encodeTrojan(p)
			} else {
				saved, err = encodeVLESS(p)
			}
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(saved)
			if err != nil || u.Query().Get("mode") != "stream-up" {
				t.Fatal(saved, err)
			}
		}
	}
}
func TestXHTTPModeExtraValidation303(t *testing.T) {
	for _, tc := range []struct {
		mode, extra string
		valid       bool
		want        string
	}{
		{"", `{"mode":"packet-up"}`, true, "packet-up"},
		{"stream-up", `{"mode":"stream-up"}`, true, "stream-up"},
		{"stream-up", `{"mode":"packet-up"}`, false, ""},
		{"", `{"mode":"invalid"}`, false, ""},
		{"", `{"mode":42}`, false, ""},
		{"", `{"mode":"stream-one","download":{"server":"example.org","server_port":443}}`, false, ""},
		{"", `{"download":{"mode":"stream-up"}}`, false, ""},
	} {
		p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.org", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Network: "xhttp", Mode: tc.mode, Extra: map[string]string{"xhttp_extra": tc.extra}}}
		out, err := buildVLESSOutbound(p)
		if (err == nil) != tc.valid {
			t.Fatalf("%+v %v", tc, err)
		}
		if tc.valid && out["transport"].(map[string]interface{})["mode"] != tc.want {
			t.Fatal(out)
		}
	}
	mask := url.QueryEscape(`{"mode":"stream-up"}`)
	_, err := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.org:443?type=xhttp&mode=packet-up&extra=" + mask)
	if err == nil {
		t.Fatal("conflicting mode accepted")
	}
}
