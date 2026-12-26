package main

import (
	"os"
	"strings"
	"testing"
)

// The web UI must not show legacy sbx-* names (internal storage keys are
// exempt) and must keep the accessibility affordances added for 1.0.5:
// a live-region toast, visible focus, reduced-motion support, touch
// targets, and AA contrast for muted text in the light theme.
func TestWebAccessibilityAffordances(t *testing.T) {
	index, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	style, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="toast" class="toast hidden" role="status" aria-live="polite"`,
	} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, want := range []string{
		"outline:3px solid #6355df",
		`@media(prefers-reduced-motion:reduce)`,
		"@media(pointer:coarse)",
		"button.small{min-height:40px}",
		".monitor-close{width:40px;height:40px",
	} {
		if !strings.Contains(string(style), want) {
			t.Fatalf("style.css missing %q", want)
		}
	}
	for _, bad := range []string{"#919bad", "#929bad", "#b2bac6", "#9ca6b6"} {
		if strings.Contains(string(style), bad) {
			t.Fatalf("style.css still uses low-contrast muted color %q", bad)
		}
	}
	lower := strings.ToLower(string(bundle) + string(index))
	for _, bad := range []string{"sbx-panel", "sbx-keenetic"} {
		if strings.Contains(lower, bad) {
			t.Fatalf("web UI still shows legacy name %q", bad)
		}
	}
}
