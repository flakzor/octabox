package main

import (
	"os"
	"strings"
	"testing"
)

// profileDetail() output is interpolated into innerHTML at its call
// sites (profile cards and the import preview), so every value it
// builds from profile data must be HTML-escaped at the source:
// profile names and servers arrive from subscriptions and pasted
// links, i.e. from untrusted senders. The call sites must not escape
// again, or entities would be rendered literally.
func TestWebProfileDetailEscapesAtSource(t *testing.T) {
	bundle, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(bundle)
	for _, want := range []string{
		"esc(server ||",
		"esc(ports ||",
		"return esc(String(network))",
		"esc((p.trojan.security",
		"esc((p.vless.security",
		"esc((p.tuic.congestionControl",
		"esc((p.tuic.udpRelayMode",
		"esc(protocol ||",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing escaped interpolation %q", want)
		}
	}
	if strings.Contains(js, "esc(profileDetail(") {
		t.Fatal("app.js double-escapes profileDetail() output at a sink")
	}
}
