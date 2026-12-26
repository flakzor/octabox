package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestartChecksCandidateOnceAndPreservesRunningOnInvalid(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	log := filepath.Join(s.ConfigDir, "checks")
	script := "#!/bin/sh\nif [ \"$1\" = check ]; then echo check >> '" + log + "'; grep -q '54321' \"$3\" && exit 1; exit 0; fi\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(s.CorePath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	var r Runner
	if err := r.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	readCount := func() int { b, _ := os.ReadFile(log); return strings.Count(string(b), "check") }
	// Candidate and private runtime configuration are checked separately.
	if n := readCount(); n != 2 {
		t.Fatalf("start check count %d", n)
	}
	if err := r.Restart(s, nil); err != nil {
		t.Fatal(err)
	}
	if n := readCount(); n != 4 {
		t.Fatalf("restart check count %d", n)
	}
	running, pid, _, _ := r.Running()
	if !running {
		t.Fatal("not running")
	}
	bad := cloneJSON(s)
	bad.Inbounds[0].Port = 54321
	if err := r.Restart(bad, nil); err == nil {
		t.Fatal("invalid config accepted")
	}
	running, pid2, _, _ := r.Running()
	if !running || pid2 != pid {
		t.Fatal("old core stopped before validation")
	}
	if n := readCount(); n != 5 {
		t.Fatalf("invalid check count %d", n)
	}
}
