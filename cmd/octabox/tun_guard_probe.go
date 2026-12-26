package main

import (
	"context"
	"strings"
)

// A probe can fail because the panel could not start its temporary core, or
// because the tested outbound did not deliver HTTP. Only the latter is a
// confirmed negative observation. An inconclusive result must never down TUN.
type tunGuardProbeFunc func(context.Context, Settings, []Profile, string) (map[string]interface{}, error)

func tunGuardProbe(ctx context.Context, settings Settings, profiles []Profile, target string, probe tunGuardProbeFunc) tunGuardObservation {
	if ctx.Err() != nil || probe == nil || target == "" || target == "direct" || target == "block" {
		return tunGuardUnknown
	}
	if _, err := testURLPair(settings); err != nil {
		return tunGuardUnknown
	}
	if strings.HasPrefix(target, "group:") {
		return tunGuardGroupProbe(ctx, settings, profiles, target, probe)
	}
	p, found := findProfile(profiles, target)
	if !found || !p.Enabled {
		return tunGuardUnknown
	}
	result, err := probe(ctx, settings, profiles, target)
	if err != nil || ctx.Err() != nil || result == nil {
		return tunGuardUnknown
	}
	if local, _ := result["probeLocalFailure"].(bool); local {
		return tunGuardUnknown
	}
	// Early failures (bad config, failure to start the temporary SOCKS service,
	// temporary core exiting) do not contain an HTTP result and are inconclusive.
	_, hasHTTP := result["httpCode"]
	ok, hasOK := result["ok"].(bool)
	if !hasHTTP || !hasOK {
		return tunGuardUnknown
	}
	if ok {
		return tunGuardSuccess
	}
	return tunGuardFailure
}

func tunGuardRealProbe(ctx context.Context, settings Settings, profiles []Profile, target string) (map[string]interface{}, error) {
	return coreRunner.testWithProbe(ctx, settings, profiles, target, false, "", 0, 0, true)
}
