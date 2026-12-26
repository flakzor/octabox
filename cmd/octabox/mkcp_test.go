package main

import (
	"net/url"
	"strings"
	"testing"
)

func TestMKCPBuildAndValidation(t *testing.T) {
	base := Profile{Name: "kcp", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Network: "mkcp", Security: "tls", Extra: map[string]string{"kcp_seed": "secret", "kcp_mtu": "1350", "kcp_tti": "50", "kcp_uplink": "12", "kcp_downlink": "100", "kcp_read_buffer": "2", "kcp_write_buffer": "3", "kcp_congestion": "true"}}}
	for _, kind := range []string{"vless", "trojan"} {
		p := cloneJSON(base)
		if kind == "trojan" {
			p.Type = kind
			p.Trojan = trojanFromVLESS(p.VLESS)
			p.VLESS = nil
		}
		out, err := buildOutbound(p)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		tr := out["transport"].(map[string]interface{})
		if tr["type"] != "mkcp" || tr["seed"] != "secret" || tr["mtu"] != uint64(1350) || tr["congestion"] != true {
			t.Fatalf("%s: %v", kind, tr)
		}
	}
	for _, tc := range []struct{ k, v string }{{"kcp_mtu", "0"}, {"kcp_mtu", "1461"}, {"kcp_tti", "101"}, {"kcp_tti", "1000"}, {"kcp_uplink", "-1"}, {"kcp_write_buffer", "33"}, {"kcp_congestion", "yes"}, {"headerType", "invalid"}, {"fm", "encodedmask"}} {
		p := cloneJSON(base)
		p.VLESS.Extra[tc.k] = tc.v
		if err := validateProfileInput(p); err == nil {
			t.Fatalf("accepted %s=%s", tc.k, tc.v)
		}
	}
	for _, field := range []string{"security", "flow"} {
		p := cloneJSON(base)
		if field == "security" {
			p.VLESS.Security = "reality"
		} else {
			p.VLESS.Flow = "xtls-rprx-vision"
		}
		if err := validateProfileInput(p); err == nil {
			t.Fatalf("accepted %s", field)
		}
	}
}
func TestMKCPLinksRoundTrip(t *testing.T) {
	for _, scheme := range []string{"vless", "trojan"} {
		u := scheme + "://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&seed=a%2Bb%2Fz&headerType=none&security=tls#test"
		var p *Profile
		var err error
		if scheme == "vless" {
			p, err = parseVLESS(u)
		} else {
			p, err = parseTrojan(u)
		}
		if err != nil {
			t.Fatal(err)
		}
		var out string
		if scheme == "vless" {
			if p.VLESS.Network != "mkcp" || p.VLESS.Extra["kcp_seed"] != "a+b/z" {
				t.Fatal(p.VLESS)
			}
			out, err = encodeVLESS(p)
		} else {
			if p.Trojan.Network != "mkcp" || p.Trojan.Extra["kcp_seed"] != "a+b/z" {
				t.Fatal(p.Trojan)
			}
			out, err = encodeTrojan(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(out)
		if err != nil || parsed.Query().Get("type") != "kcp" || parsed.Query().Get("seed") != "a+b/z" {
			t.Fatal(out, err)
		}
		if err := validateProfileInput(*p); err != nil {
			t.Fatal(err)
		}
		if warns := profileWarnings(*p); len(warns) != 0 {
			t.Fatal(warns)
		}
	}
	p, err := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&headerType=wechat&security=none")
	if err != nil {
		t.Fatal(err)
	}
	if err = validateProfileInput(*p); err == nil || !strings.Contains(err.Error(), "Header") {
		t.Fatal("unsupported header accepted", err)
	}
	_, err = parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&seed=one&kcp_seed=two")
	if err == nil {
		t.Fatal("conflicting seeds accepted")
	}

	_, err = parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&path=unknown")
	if err == nil {
		t.Fatal("unsupported kcp path silently accepted")
	}

}
