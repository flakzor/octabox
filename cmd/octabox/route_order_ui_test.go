package main

import (
	"os"
	"strings"
	"testing"
)

// The "Маршруты" sort button on the status page must be wired into the
// generic panel-display ordering: the button handler, the row identity,
// and the saved routeOrder applied by the monitor renderer.
func TestSortRoutesButtonWiredToPanelDisplay(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tail := read("../../ui-src/app-tail.js")
	for _, want := range []string{
		"routes:null",
		"kind==='inbounds'||kind==='routes'",
		"routes:'routeOrder'",
		"routes:'bindingRoutes'",
		"routes:'routeId'",
		"routes:'.route-row'",
		"'subscriptions','routes'",
		"routes:'Routes'",
		"sort-chosen',!!sort",
		"sort-dragging',!!sort",
	} {
		if !strings.Contains(tail, want) {
			t.Errorf("app-tail.js: panel display ordering is missing %q", want)
		}
	}
	monitor := read("../../ui-src/monitor.js")
	for _, want := range []string{
		"panelOrderedItems('routes'",
		"applyPanelOrder('routes')",
		`data-route-id="${esc(v.id)}"`,
	} {
		if !strings.Contains(monitor, want) {
			t.Errorf("monitor.js: route rendering is missing %q", want)
		}
	}
	index := read("web/index.html")
	for _, want := range []string{`id="sortRoutes"`, `id="sortRoutesHelp"`, `id="bindingRoutes"`} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html: missing %q", want)
		}
	}
}
