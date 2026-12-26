package main

import (
	"net/url"
	"strings"
	"testing"
)

func TestLegacyMaskImport302(t *testing.T) {
	mask := `{"udp":[{"settings":{"header":"","value":""},"type":"mkcp-legacy"}]}`
	for _, scheme := range []string{"trojan", "vless"} {
		raw := scheme + "://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&security=none&mtu=1350&tti=20&fm=" + url.QueryEscape(mask)
		var p *Profile
		var err error
		if scheme == "trojan" {
			p, err = parseTrojan(raw)
		} else {
			p, err = parseVLESS(raw)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = validateProfileInput(*p); err != nil {
			t.Fatal(err)
		}
		out, err := buildOutbound(*p)
		if err != nil {
			t.Fatal(err)
		}
		tr := out["transport"].(map[string]interface{})
		if tr["mtu"] != uint64(1350) || tr["tti"] != uint64(20) || tr["seed"] != nil || tr["header_type"] != nil {
			t.Fatalf("%v", tr)
		}
		if warnings := profileWarnings(*p); len(warnings) > 0 {
			t.Fatal(warnings)
		}
		var link string
		if scheme == "trojan" {
			link, err = encodeTrojan(p)
		} else {
			link, err = encodeVLESS(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		var p2 *Profile
		if scheme == "trojan" {
			p2, err = parseTrojan(link)
		} else {
			p2, err = parseVLESS(link)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = validateProfileInput(*p2); err != nil {
			t.Fatal(err)
		}
	}
}
func TestLegacyMaskFailClosed302(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"udp":[]}`, `{"udp":[{"type":"noise","Type":"mkcp-legacy","settings":{}}]}`, `{"udp":[{"type":"mkcp-legacy","settings":{"header":null}}]}`, `{"udp":[{"type":"noise","settings":{}}]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{"header":"dns","value":""}}]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{"header":"","value":"secret"}}]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{"value":"","extra":true}}]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{}}],"tcp":[]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{}},{"type":"noise","settings":{}}]}`,
		`{"udp":[{"type":"mkcp-legacy","type":"noise","settings":{}}]}`,
		`{"udp":[{"type":"mkcp-legacy","settings":{}}]} {}`,
	} {
		if err := validateEmptyLegacyMask(map[string]string{"fm": raw}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	valid := `{"udp":[{"type":"mkcp-legacy","settings":{}}]}`
	for _, e := range []map[string]string{{"fm": valid, "seed": "x"}, {"fm": valid, "headerType": "srtp"}, {"fm": valid, "finalmask": valid}} {
		if err := validateEmptyLegacyMask(e); err == nil {
			t.Errorf("accepted conflicting %v", e)
		}
	}
	for _, q := range []string{"mtu=1350&kcp_mtu=1400", "tti=20&kcp_tti=30"} {
		_, err := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?type=kcp&" + q)
		if err == nil || !strings.Contains(err.Error(), "противоречивые") {
			t.Fatal(q, err)
		}
	}
}
