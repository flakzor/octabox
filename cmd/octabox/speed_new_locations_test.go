package main

import (
	"context"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNewSpeedServerMappings(t *testing.T) {
	cases := []struct{ id, name, host, path string }{
		{"libre-fra", "LibreSpeed (Франкфурт)", "fra.speedtest.clouvider.net", "/backend/garbage.php"},
		{"libre-prg", "LibreSpeed (Прага)", "speedtest.cesnet.cz", "/backend/garbage.php"},
		{"libre-beg", "LibreSpeed (Белград)", "speedtest1.sox.rs", "/librespeed/backend/garbage.php"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			s, ok := lookupSpeedServer(tc.id)
			if !ok || s.name != tc.name || s.ranged || !s.streaming {
				t.Fatalf("unexpected mapping: %+v %v", s, ok)
			}
			u, e := url.Parse(s.target)
			if e != nil || u.Scheme != "https" || u.Hostname() != tc.host || u.Path != tc.path || u.Query().Get("ckSize") != "48" {
				t.Fatalf("bad URL %q: %v", s.target, e)
			}
			if e = validateTestURL(s.target); e != nil {
				t.Fatal(e)
			}
		})
	}
}

// Opt-in: real internet through the same authenticated SOCKS5 probe used in
// production. It verifies protocol and first 5 MB, not end-to-end router speed.
func TestNewSpeedServersLiveSOCKS(t *testing.T) {
	if os.Getenv("SBX_LIVE_SPEED_CHECK") != "1" {
		t.Skip("live network check not enabled")
	}
	for _, id := range []string{"libre-fra", "libre-prg", "libre-beg"} {
		t.Run(id, func(t *testing.T) {
			s, ok := lookupSpeedServer(id)
			if !ok {
				t.Fatal(id)
			}
			u, e := url.Parse(s.target)
			if e != nil {
				t.Fatal(e)
			}
			port := speedMockSOCKS(t, net.JoinHostPort(u.Hostname(), "443"))
			code, n, _, err := socksDownloadOptions(context.Background(), port, s.target, 30*time.Second, nil, "audit-user", "audit-password", 5000000, s.ranged, s.streaming)
			if err != nil || code != 200 || n != 5000000 {
				t.Fatalf("HTTP %d bytes=%d err=%v", code, n, err)
			}
			t.Logf("%s verified %d bytes through authenticated SOCKS", strings.TrimSpace(s.name), n)
		})
	}
}
