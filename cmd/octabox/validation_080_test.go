package main

import (
	"strings"
	"testing"
)

func TestRejectedCandidateKeepsCoreAndReports(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	r := &Runner{}
	if err := r.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	_, pid, _, _ := r.Running()
	next := s
	next.Inbounds = cloneJSON(s.Inbounds)
	next.Inbounds[0].Port = 54321
	err := r.Restart(next, nil)
	if err == nil || !strings.Contains(err.Error(), "прежнее ядро не остановлено") {
		t.Fatalf("preflight status: %v", err)
	}
	if running, after, _, _ := r.Running(); !running || after != pid {
		t.Fatalf("old core changed: running=%v pid=%d", running, after)
	}
}
