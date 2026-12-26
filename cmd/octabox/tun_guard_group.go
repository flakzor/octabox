package main

import (
	"context"
	"fmt"
	"strings"
)

// A group member is checked independently: a temporary group could select a
// different member from the live core and its failures would be ambiguous.
// Bound concurrent socket usage on the router, even for a 100-member group.
const maxGroupProbeConcurrency = 8

type guardedGroup struct {
	Group   FallbackGroup
	Members []Profile
}

func guardedGroupFor(s Settings, profiles []Profile, target string) (guardedGroup, error) {
	var out guardedGroup
	if !strings.HasPrefix(target, "group:") {
		return out, fmt.Errorf("not a group")
	}
	found := false
	for _, g := range s.Groups {
		if "group:"+g.ID == target {
			if found {
				return out, fmt.Errorf("duplicate group")
			}
			out.Group = g
			found = true
		}
	}
	if !found || (out.Group.Type != "" && out.Group.Type != "fallback" && out.Group.Type != "urltest") || len(out.Group.Profiles) == 0 || len(out.Group.Profiles) > 100 {
		return out, fmt.Errorf("group unavailable")
	}
	seen := map[string]bool{}
	for _, id := range out.Group.Profiles {
		p, ok := findProfile(profiles, id)
		if !ok || !p.Enabled || seen[id] {
			return guardedGroup{}, fmt.Errorf("group member unavailable")
		}
		seen[id] = true
		out.Members = append(out.Members, p)
	}
	return out, nil
}

func tunGuardGroupProbe(ctx context.Context, s Settings, profiles []Profile, target string, probe tunGuardProbeFunc) tunGuardObservation {
	group, err := guardedGroupFor(s, profiles, target)
	if err != nil || probe == nil || ctx.Err() != nil {
		return tunGuardUnknown
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct{ observation tunGuardObservation }
	jobs := make(chan string, len(group.Members))
	results := make(chan result, len(group.Members))
	for _, p := range group.Members {
		jobs <- p.ID
	}
	close(jobs)
	count := len(group.Members)
	if count > maxGroupProbeConcurrency {
		count = maxGroupProbeConcurrency
	}
	for i := 0; i < count; i++ {
		go func() {
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				r := tunGuardProbe(ctx, s, profiles, id, probe)
				select {
				case results <- result{r}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	unknown := false
	for range group.Members {
		select {
		case <-ctx.Done():
			return tunGuardUnknown
		case r := <-results:
			if r.observation == tunGuardSuccess {
				return tunGuardSuccess
			}
			if r.observation != tunGuardFailure {
				unknown = true
			}
		}
	}
	if unknown {
		return tunGuardUnknown
	}
	return tunGuardFailure
}
