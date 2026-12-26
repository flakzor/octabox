package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureGuardGroup(n int) (Settings, []Profile) {
	s := DefaultSettings()
	g := FallbackGroup{ID: "g", Name: "group", Type: "fallback"}
	p := []Profile{}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("p%d", i)
		g.Profiles = append(g.Profiles, id)
		p = append(p, Profile{ID: id, Name: id, Enabled: true})
	}
	s.Groups = []FallbackGroup{g}
	return s, p
}
func TestGuardGroupTruthTable(t *testing.T) {
	s, p := fixtureGuardGroup(3)
	for _, tc := range []struct {
		a, b, c tunGuardObservation
		want    tunGuardObservation
	}{{tunGuardFailure, tunGuardFailure, tunGuardFailure, tunGuardFailure}, {tunGuardFailure, tunGuardUnknown, tunGuardFailure, tunGuardUnknown}, {tunGuardFailure, tunGuardUnknown, tunGuardSuccess, tunGuardSuccess}, {tunGuardSuccess, tunGuardSuccess, tunGuardSuccess, tunGuardSuccess}} {
		values := map[string]tunGuardObservation{"p0": tc.a, "p1": tc.b, "p2": tc.c}
		probe := func(_ context.Context, _ Settings, _ []Profile, id string) (map[string]interface{}, error) {
			switch values[id] {
			case tunGuardSuccess:
				return map[string]interface{}{"ok": true, "httpCode": 204}, nil
			case tunGuardFailure:
				return map[string]interface{}{"ok": false, "httpCode": 0}, nil
			default:
				return nil, fmt.Errorf("local failure")
			}
		}
		if got := tunGuardProbe(context.Background(), s, p, "group:g", probe); got != tc.want {
			t.Fatalf("%+v got %v", tc, got)
		}
	}
	s.Groups[0].Profiles = nil
	if got := tunGuardProbe(context.Background(), s, p, "group:g", nil); got != tunGuardUnknown {
		t.Fatal(got)
	}
}
func TestGuardGroupParallelBoundAndCancellation(t *testing.T) {
	s, p := fixtureGuardGroup(16)
	var active, max atomic.Int32
	probe := func(ctx context.Context, _ Settings, _ []Profile, id string) (map[string]interface{}, error) {
		a := active.Add(1)
		defer active.Add(-1)
		for old := max.Load(); a > old; old = max.Load() {
			if max.CompareAndSwap(old, a) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(80 * time.Millisecond):
			return map[string]interface{}{"ok": false, "httpCode": 0}, nil
		}
	}
	start := time.Now()
	if got := tunGuardProbe(context.Background(), s, p, "group:g", probe); got != tunGuardFailure {
		t.Fatal(got)
	}
	elapsed := time.Since(start)
	if max.Load() != int32(maxGroupProbeConcurrency) || elapsed > 650*time.Millisecond {
		t.Fatalf("concurrency %d duration %v", max.Load(), elapsed)
	}
	t.Logf("16 failing members: %v, max concurrent %d", elapsed, max.Load())
	s, p = fixtureGuardGroup(4)
	var started sync.WaitGroup
	started.Add(4)
	var cancelled atomic.Int32
	probe = func(ctx context.Context, _ Settings, _ []Profile, id string) (map[string]interface{}, error) {
		started.Done()
		if id == "p0" {
			started.Wait()
			return map[string]interface{}{"ok": true, "httpCode": 204}, nil
		}
		<-ctx.Done()
		cancelled.Add(1)
		return nil, ctx.Err()
	}
	start = time.Now()
	if got := tunGuardProbe(context.Background(), s, p, "group:g", probe); got != tunGuardSuccess || time.Since(start) > time.Second {
		t.Fatalf("slow success %v", got)
	}
	deadline := time.Now().Add(time.Second)
	for cancelled.Load() != 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if cancelled.Load() != 3 {
		t.Fatalf("other probes not cancelled: %d", cancelled.Load())
	}
}
func TestGuardGroupConfigAndJournal(t *testing.T) {
	s, p := fixtureGuardGroup(2)
	s.Inbounds = []ManagedInbound{{ID: "i", Type: "socks", Enabled: true, MonitorOutbound: true, Target: "group:g"}}
	if err := validateOutboundMonitoring(s, p); err != nil {
		t.Fatal(err)
	}
	in := s.Inbounds[0]
	a, err := tunRecoverySignature(in, s, p)
	if err != nil {
		t.Fatal(err)
	}
	p[0].Name = "changed"
	b, err := tunRecoverySignature(in, s, p)
	if err != nil || a == b {
		t.Fatal("profile change not bound", err)
	}
	p[0].Name = "p0"
	s.Groups[0].Profiles = []string{"p1", "p0"}
	c, err := tunRecoverySignature(in, s, p)
	if err != nil || a == c {
		t.Fatal("group change not bound", err)
	}
	s.Groups[0].Profiles = []string{"p0", "p1"}
	s.TestURL2 = "https://example.org/check"
	d, err := tunRecoverySignature(in, s, p)
	if err != nil || a == d {
		t.Fatal("second site not bound", err)
	}
	p[1].Enabled = false
	if err := validateOutboundMonitoring(s, p); err == nil {
		t.Fatal("disabled member accepted")
	}
}

func TestGroupMonitorIgnoresChangedGroupAndMember(t *testing.T) {
	app, m, cleanup := guardTestApp(t, "socks", "")
	m.groupProbe = nil
	defer cleanup()
	s, p := app.store.Snapshot()
	second := cloneJSON(p[0])
	second.ID = "p2"
	second.Name = "second"
	p = append(p, second)
	s.Groups = []FallbackGroup{{ID: "g", Name: "group", Type: "urltest", Profiles: []string{"out", "p2"}}}
	s.Inbounds[0].Target = "group:g"
	app.store.mu.Lock()
	app.store.Settings = s
	app.store.Profiles = p
	app.store.mu.Unlock()
	coreRunner.activeSettings = cloneJSON(s)
	coreRunner.activeProfiles = cloneJSON(p)
	var once sync.Once
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		once.Do(func() {
			app.settingsMu.Lock()
			app.store.mu.Lock()
			app.store.Profiles[1].Name = "changed while probing"
			app.store.mu.Unlock()
			app.settingsMu.Unlock()
		})
		return map[string]interface{}{"ok": false, "httpCode": 0}, nil
	}
	m.check(context.Background(), "in")
	if len(m.statuses()) != 0 {
		t.Fatal("accepted obsolete group probe", m.statuses())
	}
	app.store.mu.Lock()
	app.store.Profiles[1].Name = "second"
	app.store.mu.Unlock()
	once = sync.Once{}
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		once.Do(func() {
			app.settingsMu.Lock()
			app.store.mu.Lock()
			app.store.Settings.Groups[0].Profiles = []string{"p2", "out"}
			app.store.mu.Unlock()
			app.settingsMu.Unlock()
		})
		return map[string]interface{}{"ok": false, "httpCode": 0}, nil
	}
	m.check(context.Background(), "in")
	if len(m.statuses()) != 0 {
		t.Fatal("accepted obsolete group order", m.statuses())
	}
}

func TestGroupCoreLocalFailuresRemainUnknown(t *testing.T) {
	s, p := fixtureGuardGroup(2)
	s.CorePath = "/nonexistent/core"
	if got := tunGuardGroupCoreProbe(context.Background(), s, p, "group:g"); got != tunGuardUnknown {
		t.Fatalf("missing core should be unknown: %v", got)
	}
	s.TestURL = "file:///etc/passwd"
	if got := tunGuardGroupCoreProbe(context.Background(), s, p, "group:g"); got != tunGuardUnknown {
		t.Fatalf("invalid URL should be unknown: %v", got)
	}
	s, p = fixtureGuardGroup(2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := tunGuardGroupCoreProbe(ctx, s, p, "group:g"); got != tunGuardUnknown {
		t.Fatalf("cancelled should be unknown: %v", got)
	}
}
