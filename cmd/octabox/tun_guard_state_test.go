package main

import (
	"testing"
	"time"
)

func TestTunGuardFailureAndRecovery(t *testing.T) {
	var s tunGuardState
	now := time.Now()
	step := func(up bool, obs tunGuardObservation) tunGuardAction {
		now = now.Add(4 * time.Second)
		return s.decision("gen", true, true, up, 11, obs, now, 3, 2)
	}
	for i := 0; i < 2; i++ {
		if x := step(true, tunGuardFailure); x != tunGuardNoAction {
			t.Fatal(x)
		}
	}
	if s.failSince.IsZero() {
		t.Fatal("failure streak not anchored")
	}
	anchor := s.failSince
	if x := step(true, tunGuardFailure); x != tunGuardRequestDown {
		t.Fatal(x)
	}
	if !s.failSince.Equal(anchor) {
		t.Fatal("anchor moved during the streak")
	}
	s.completed(tunGuardRequestDown, 11, false)
	if s.ownedIfindex != 0 {
		t.Fatal("claimed a failed operation")
	}
	if s.failSince.IsZero() {
		t.Fatal("unverified operation must keep the anchor")
	}
	s.completed(tunGuardRequestDown, 11, true)
	if x := step(false, tunGuardSuccess); x != tunGuardNoAction {
		t.Fatal(x)
	}
	if s.successSince.IsZero() {
		t.Fatal("restore streak not anchored")
	}
	if x := step(false, tunGuardSuccess); x != tunGuardRequestUp {
		t.Fatal(x)
	}
	s.completed(tunGuardRequestUp, 11, true)
	if s.ownedIfindex != 0 {
		t.Fatal("ownership not cleared")
	}
	if !s.failSince.IsZero() || !s.successSince.IsZero() {
		t.Fatal("anchor survived completed")
	}
}

func TestTunGuardFailureAnchorLifecycle(t *testing.T) {
	var s tunGuardState
	base := time.Now()
	if s.decision("g", true, true, true, 7, tunGuardFailure, base, 2, 2) != tunGuardNoAction {
		t.Fatal("first failure must not act")
	}
	if !s.failSince.Equal(base) {
		t.Fatal("anchor must be the first failure of the streak")
	}
	second := base.Add(20 * time.Second)
	if s.decision("g", true, true, true, 7, tunGuardFailure, second, 2, 2) != tunGuardRequestDown {
		t.Fatal("spaced second failure must act")
	}
	if !s.failSince.Equal(base) {
		t.Fatal("anchor moved within the streak")
	}
	s.completed(tunGuardRequestDown, 7, true)
	if !s.failSince.IsZero() {
		t.Fatal("anchor survived completed")
	}
	// An inconclusive check cancels the streak and its anchor.
	if s.decision("g", true, true, true, 7, tunGuardFailure, base, 2, 2) != tunGuardNoAction {
		t.Fatal("first failure must not act")
	}
	if s.decision("g", true, true, true, 7, tunGuardUnknown, base.Add(time.Second), 2, 2) != tunGuardNoAction {
		t.Fatal("unknown acted")
	}
	if !s.failSince.IsZero() {
		t.Fatal("unknown kept the anchor")
	}
	// A success cancels the streak too.
	if s.decision("g", true, true, true, 7, tunGuardFailure, base, 2, 2) != tunGuardNoAction {
		t.Fatal("first failure must not act")
	}
	if s.decision("g", true, true, true, 7, tunGuardSuccess, base.Add(time.Second), 2, 2) != tunGuardNoAction {
		t.Fatal("success acted")
	}
	if !s.failSince.IsZero() || s.failures != 0 {
		t.Fatal("success kept the streak")
	}
}

func TestTunGuardDoesNotRestoreUserDownOrReplacement(t *testing.T) {
	var s tunGuardState
	now := time.Now()
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second)
		if x := s.decision("g", true, true, false, 7, tunGuardSuccess, now, 1, 1); x != tunGuardNoAction {
			t.Fatal(x)
		}
	}
	s.completed(tunGuardRequestDown, 7, true)
	now = now.Add(time.Second)
	if x := s.decision("g", true, true, false, 8, tunGuardSuccess, now, 1, 1); x != tunGuardNoAction {
		t.Fatal(x)
	}
	if s.ownedIfindex != 0 {
		t.Fatal("replacement still owned")
	}
}

func TestTunGuardUnknownAndGenerationReset(t *testing.T) {
	var s tunGuardState
	now := time.Now()
	for _, x := range []tunGuardObservation{tunGuardFailure, tunGuardUnknown, tunGuardFailure} {
		now = now.Add(time.Second)
		if s.decision("a", true, true, true, 7, x, now, 2, 2) != tunGuardNoAction {
			t.Fatal("nonconsecutive failures")
		}
	}
	s.completed(tunGuardRequestDown, 7, true)
	now = now.Add(time.Second)
	if s.decision("b", true, true, false, 7, tunGuardSuccess, now, 1, 2) != tunGuardNoAction {
		t.Fatal("must re-probe new configuration")
	}
	if s.ownedIfindex != 7 {
		t.Fatal("ownership lost on configuration change")
	}
}

func TestTunGuardDisallowedInputs(t *testing.T) {
	var s tunGuardState
	now := time.Now()
	if s.decision("a", false, true, true, 1, tunGuardFailure, now, 1, 1) != tunGuardNoAction {
		t.Fatal("disabled")
	}
	if s.decision("a", true, false, true, 1, tunGuardFailure, now, 1, 1) != tunGuardNoAction {
		t.Fatal("core stopped")
	}
	if s.decision("a", true, true, true, 0, tunGuardFailure, now, 1, 1) != tunGuardNoAction {
		t.Fatal("bad ifindex")
	}
	if s.decision("a", true, true, true, 1, tunGuardFailure, now, 0, 1) != tunGuardNoAction {
		t.Fatal("bad threshold")
	}
	if !s.failSince.IsZero() {
		t.Fatal("disallowed input kept the anchor")
	}
}
