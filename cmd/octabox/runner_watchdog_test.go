package main

import (
	"testing"
	"time"
)

// The fake core accepts start and then dies on its own; the watchdog must
// bring it back with a new pid, and a planned Stop must stay stopped.
func TestWatchdogRestartsUnexpectedExit(t *testing.T) {
	oldDelays := coreWatchdogDelays
	coreWatchdogDelays = []time.Duration{50 * time.Millisecond}
	defer func() { coreWatchdogDelays = oldDelays }()
	oldProbe := coreReadyProbeTimeout
	coreReadyProbeTimeout = 300 * time.Millisecond
	defer func() { coreReadyProbeTimeout = oldProbe }()

	s := testFakeSettings(t, "sleep 2; exit 3")
	r := &Runner{}
	if err := r.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	_, pid1, _, _ := r.Running()
	if pid1 == 0 {
		t.Fatal("no pid after start")
	}
	deadline := time.Now().Add(15 * time.Second)
	restarted := false
	for time.Now().Before(deadline) {
		running, pid, _, _ := r.Running()
		if running && pid != 0 && pid != pid1 {
			restarted = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !restarted {
		t.Fatalf("watchdog did not restart core (first pid %d)", pid1)
	}
	if err := r.Stop(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "core stopped", func() bool {
		running, _, _, _ := r.Running()
		return !running
	})
	// A planned stop must stay stopped: give a misbehaving watchdog
	// several delay cycles to wrongly restart the core, then re-check.
	time.Sleep(300 * time.Millisecond)
	if running, _, _, _ := r.Running(); running {
		t.Fatal("core restarted after planned stop")
	}
}
