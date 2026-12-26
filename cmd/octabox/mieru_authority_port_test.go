package main

import "testing"

func TestMieruAuthorityPort(t *testing.T) {
	for _, tc := range []struct {
		link string
		ok   bool
	}{
		{"mierus://user:pass@example.com:20100?port=20100-20120&protocol=UDP", true},
		{"mierus://user:pass@example.com:20120?port=20100-20120&protocol=UDP", true},
		{"mierus://user:pass@[2001:db8::1]:20100?port=20100&protocol=UDP", true},
		{"mierus://user:pass@example.com?port=20100-20120&protocol=UDP", true},
		{"mierus://user:pass@example.com:20121?port=20100-20120&protocol=UDP", false},
		{"mierus://user:pass@example.com:0?port=20100&protocol=UDP", false},
		{"mierus://user:pass@example.com:65536?port=20100&protocol=UDP", false},
		{"mierus://user:pass@example.com:20100?protocol=UDP", false},
		{"mierus://user:pass@example.com:20100/path?port=20100&protocol=UDP", false},
	} {
		p, err := parseMieru(tc.link)
		if (err == nil) != tc.ok {
			t.Errorf("%s: error %v", tc.link, err)
			continue
		}
		if err == nil && p.Mieru.Bindings[0].Port == "20100-20120" && p.Mieru.Bindings[0].Protocol != "UDP" {
			t.Fatal("range transport changed")
		}
	}
	p, err := parseMieru("mierus://user:pass@example.com:20100?profile=test&mtu=1400&multiplexing=MULTIPLEXING_MIDDLE&handshake-mode=HANDSHAKE_STANDARD&port=20100-20120&protocol=UDP&traffic-pattern=CMiaipgGGgQIARAKKgQIQBAg#test")
	if err != nil || p.Mieru.Server != "example.com" || p.Mieru.Bindings[0].Port != "20100-20120" {
		t.Fatalf("import: %#v %v", p, err)
	}
}
