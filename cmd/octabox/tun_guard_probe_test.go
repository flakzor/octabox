package main

import (
	"context"
	"errors"
	"testing"
)

func TestTunGuardProbeClassifiesFailuresConservatively(t *testing.T) {
	profiles := []Profile{{ID: "p", Enabled: true}}
	tests := []struct {
		name   string
		result map[string]interface{}
		err    error
		want   tunGuardObservation
	}{
		{"success", map[string]interface{}{"ok": true, "httpCode": 204}, nil, tunGuardSuccess},
		{"timeout", map[string]interface{}{"ok": false, "httpCode": 0, "error": "timeout"}, nil, tunGuardFailure},
		{"bad http", map[string]interface{}{"ok": false, "httpCode": 503}, nil, tunGuardFailure},
		{"startup error", map[string]interface{}{"ok": false, "error": "core stopped"}, nil, tunGuardUnknown},
		{"local SOCKS failure", map[string]interface{}{"ok": false, "httpCode": 0, "probeLocalFailure": true}, nil, tunGuardUnknown},
		{"launch failure", nil, errors.New("disk full"), tunGuardUnknown},
		{"invalid result", map[string]interface{}{"ok": true}, nil, tunGuardUnknown},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tunGuardProbe(context.Background(), Settings{TestURL: "https://example.com/check"}, profiles, "p", func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
				return tc.result, tc.err
			})
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
func TestTunGuardProbeRejectsAmbiguousTargetsAndCancellation(t *testing.T) {
	called := false
	probe := func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		called = true
		return map[string]interface{}{"ok": true, "httpCode": 200}, nil
	}
	p := []Profile{{ID: "p", Enabled: true}, {ID: "disabled", Enabled: false}}
	for _, target := range []string{"", "direct", "block", "group:g", "missing", "disabled"} {
		if got := tunGuardProbe(context.Background(), Settings{TestURL: "https://example.com/check"}, p, target, probe); got != tunGuardUnknown {
			t.Fatalf("%q: %v", target, got)
		}
	}
	if called {
		t.Fatal("probe called for ambiguous target")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := tunGuardProbe(ctx, Settings{TestURL: "https://example.com/check"}, p, "p", probe); got != tunGuardUnknown {
		t.Fatal(got)
	}
	if called {
		t.Fatal("probe called after cancellation")
	}
}
