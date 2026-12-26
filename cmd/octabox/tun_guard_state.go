package main

import "time"

// tunGuardState is deliberately separate from user settings. A downed link is
// owned only when the guard actually changed it; it must never restore a link
// that was already down or that has been replaced by another interface.
// This state machine alone does not perform network operations.
//
// failSince anchors the first failure of the current streak. The decision
// needs no window of its own: the monitor schedules the decisive confirmation
// probe one failure window after this anchor, so two close observations can
// never accumulate into a transition.
type tunGuardState struct {
	generation   string
	ownedIfindex int
	failures     int
	successes    int
	failSince    time.Time
	successSince time.Time
}

type tunGuardObservation uint8

const (
	tunGuardUnknown tunGuardObservation = iota
	tunGuardFailure
	tunGuardSuccess
)

type tunGuardAction uint8

const (
	tunGuardNoAction tunGuardAction = iota
	tunGuardRequestDown
	tunGuardRequestUp
)

// decision assumes the caller has checked that the observation still belongs
// to the active configuration and process. Unknown does not advance either
// counter; consecutive confirmed outcomes are required for a transition.
func (s *tunGuardState) decision(generation string, enabled, running, linkUp bool, ifindex int, result tunGuardObservation, now time.Time, failureLimit, successLimit int) tunGuardAction {
	if s.generation != generation {
		// Retain ownership only for the identical, still-down interface. A
		// changed target/configuration must be re-probed before restoring it.
		owned := 0
		if enabled && running && s.ownedIfindex == ifindex && ifindex > 0 && !linkUp {
			owned = ifindex
		}
		*s = tunGuardState{generation: generation, ownedIfindex: owned}
	}
	if !enabled || !running || generation == "" || ifindex <= 0 || failureLimit < 1 || successLimit < 1 {
		s.failures, s.successes = 0, 0
		s.failSince = time.Time{}
		s.successSince = time.Time{}
		return tunGuardNoAction
	}
	if s.ownedIfindex != 0 && s.ownedIfindex != ifindex {
		s.ownedIfindex = 0
		s.failures, s.successes = 0, 0
		s.failSince = time.Time{}
		s.successSince = time.Time{}
	}
	if result == tunGuardUnknown {
		s.failures, s.successes = 0, 0
		s.failSince = time.Time{}
		s.successSince = time.Time{}
		return tunGuardNoAction
	}
	if s.ownedIfindex == 0 {
		s.successes = 0
		s.successSince = time.Time{}
		if !linkUp || result != tunGuardFailure {
			s.failures = 0
			s.failSince = time.Time{}
			return tunGuardNoAction
		}
		if s.failures == 0 {
			s.failSince = now
		}
		if s.failures < failureLimit {
			s.failures++
		}
		if s.failures >= failureLimit {
			return tunGuardRequestDown
		}
		return tunGuardNoAction
	}
	// An administrator or external service has already restored the interface.
	if linkUp {
		s.ownedIfindex = 0
		s.failures, s.successes = 0, 0
		s.failSince = time.Time{}
		s.successSince = time.Time{}
		return tunGuardNoAction
	}
	s.failures = 0
	s.failSince = time.Time{}
	if result != tunGuardSuccess {
		s.successes = 0
		s.successSince = time.Time{}
		return tunGuardNoAction
	}
	if s.successes == 0 {
		s.successSince = now
	}
	if s.successes < successLimit {
		s.successes++
	}
	if s.successes >= successLimit {
		return tunGuardRequestUp
	}
	return tunGuardNoAction
}

// Only acknowledge after the operation is verified against the same ifindex.
func (s *tunGuardState) completed(action tunGuardAction, ifindex int, verified bool) {
	if !verified || ifindex <= 0 {
		return
	}
	switch action {
	case tunGuardRequestDown:
		s.ownedIfindex = ifindex
	case tunGuardRequestUp:
		if s.ownedIfindex == ifindex {
			s.ownedIfindex = 0
		}
	}
	s.failures, s.successes = 0, 0
	s.failSince = time.Time{}
	s.successSince = time.Time{}
}
