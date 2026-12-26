package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

func guardTestApp(t *testing.T, typ, name string) (*App, *tunMonitor, func()) {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	previous := coreRunner
	p := Profile{ID: "out", Name: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 12345, UUID: "00000000-0000-4000-8000-000000000001"}}
	in := ManagedInbound{ID: "in", Type: typ, Enabled: true, MonitorOutbound: true, Target: p.ID, InterfaceName: name, Address: "172.31.250.1/30"}
	settings := DefaultSettings()
	settings.Inbounds = []ManagedInbound{in}
	settings.TestURL = "http://example.org/"
	store := NewStore(t.TempDir())
	store.Settings = settings
	store.Profiles = []Profile{p}
	coreRunner = &Runner{cmd: cmd, startedAt: time.Now(), activeSettings: cloneJSON(settings), activeProfiles: []Profile{p}}
	app := &App{store: store}
	m := newTunMonitor(app)
	cleanup := func() { cmd.Process.Kill(); cmd.Wait(); coreRunner = previous }
	return app, m, cleanup
}
func TestTunMonitorSocksReportsAndDoesNotTouchLinks(t *testing.T) {
	_, m, cleanup := guardTestApp(t, "socks", "")
	defer cleanup()
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": false, "httpCode": 0}, nil
	}
	m.change = func(string, int, bool) error { t.Fatal("SOCKS changed interface"); return nil }
	m.check(context.Background(), "in")
	if got := m.statuses()["in"]; got != "недоступен" {
		t.Fatal(got)
	}
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": true, "httpCode": 204}, nil
	}
	m.check(context.Background(), "in")
	if got := m.statuses()["in"]; got != "доступен" {
		t.Fatal(got)
	}
}
func TestTunMonitorIgnoresStaleProbe(t *testing.T) {
	app, m, cleanup := guardTestApp(t, "socks", "")
	defer cleanup()
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		app.settingsMu.Lock()
		app.store.mu.Lock()
		app.store.Settings.TestURL = "http://changed.example/"
		app.store.mu.Unlock()
		app.settingsMu.Unlock()
		return map[string]interface{}{"ok": false, "httpCode": 0}, nil
	}
	m.check(context.Background(), "in")
	if len(m.statuses()) != 0 {
		t.Fatal("accepted stale result", m.statuses())
	}
}
func TestTunMonitorLiveDownUpAndDisable(t *testing.T) {
	if os.Getenv("SBX_GUARD_NETNS_TEST") != "1" {
		t.Skip("requires disposable network namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	init, e := os.Readlink("/proc/1/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	if self == init || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	if out, e := exec.Command("ip", "tuntap", "add", "dev", "sbxguard1", "mode", "tun").CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	defer exec.Command("ip", "link", "del", "sbxguard1").Run()
	if e := exec.Command("ip", "link", "set", "sbxguard1", "up").Run(); e != nil {
		t.Fatal(e)
	}
	app, m, cleanup := guardTestApp(t, "tun", "sbxguard1")
	defer cleanup()
	// The fixture uses a persistent TUN and a fake sleep core; ownership is
	// mocked here. Real fd ownership is covered by the sing-box E2E test.
	m.tunOwner = func(int, string) error { return nil }
	available := false
	m.probe = func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": available, "httpCode": 0}, nil
	}
	up := func() bool {
		i, e := net.InterfaceByName("sbxguard1")
		if e != nil {
			t.Fatal(e)
		}
		return i.Flags&net.FlagUp != 0
	}
	// Runtime addresses matter too: an administrator can add IPv6 without
	// changing the panel configuration. The guard must not take that link down.
	if out, e := exec.Command("ip", "-6", "addr", "add", "fd42:abc::1/126", "dev", "sbxguard1", "nodad").CombinedOutput(); e != nil {
		t.Fatalf("add IPv6: %v %s", e, out)
	}
	for i := 0; i < 4; i++ {
		m.check(context.Background(), "in")
	}
	if !up() {
		t.Fatal("guard downed runtime IPv6 interface")
	}
	if out, e := exec.Command("ip", "-6", "addr", "del", "fd42:abc::1/126", "dev", "sbxguard1").CombinedOutput(); e != nil {
		t.Fatalf("delete IPv6: %v %s", e, out)
	}
	for i := 0; i < 1; i++ {
		m.check(context.Background(), "in")
		if !up() {
			t.Fatal("down too early")
		}
	}
	m.check(context.Background(), "in")
	if up() {
		t.Fatal("not down")
	}
	available = true
	m.check(context.Background(), "in")
	if up() {
		t.Fatal("up too early")
	}
	m.check(context.Background(), "in")
	if !up() {
		t.Fatal("not restored")
	}
	available = false
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("not down on second failure")
	}
	// A different live process cannot claim a journal owned by the old core.
	replacement := exec.Command("sleep", "60")
	if e := replacement.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { replacement.Process.Kill(); replacement.Wait() }()
	coreRunner.mu.Lock()
	coreRunner.cmd = replacement
	coreRunner.startedAt = time.Now()
	coreRunner.mu.Unlock()
	available = true
	m.check(context.Background(), "in")
	m.check(context.Background(), "in")
	if up() {
		t.Fatal("restored interface owned by a different process")
	}
	if e := exec.Command("ip", "link", "set", "sbxguard1", "up").Run(); e != nil {
		t.Fatal(e)
	}
	if e := m.tunRemoveLocked("in"); e != nil {
		t.Fatal(e)
	}
	available = false
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("not down after restart")
	}
	app.store.mu.Lock()
	app.store.Settings.Inbounds[0].MonitorOutbound = false
	app.store.mu.Unlock()
	m.change = func(string, int, bool) error { return errors.New("simulated failure") }
	m.cycle(context.Background())
	if up() || m.entries["in"].state.ownedIfindex == 0 {
		t.Fatal("failed restore lost ownership")
	}
	m.change = tunGuardLinkChange
	m.cycle(context.Background())
	if !up() {
		t.Fatal("disabling monitor did not restore")
	}
}

func TestValidateOutboundMonitoring(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "x", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "group:bad", Address: "172.31.250.1/30"}}
	p := []Profile{{ID: "ok", Enabled: true}}
	if validateOutboundMonitoring(s, p) == nil {
		t.Fatal("accepted group")
	}
	s.Inbounds[0].Target = "direct"
	if validateOutboundMonitoring(s, p) == nil {
		t.Fatal("accepted direct")
	}
	s.Inbounds[0].Target = "missing"
	if validateOutboundMonitoring(s, p) == nil {
		t.Fatal("accepted missing")
	}
	s.Inbounds[0].Target = "ok"
	if e := validateOutboundMonitoring(s, p); e != nil {
		t.Fatal(e)
	}
	s.Inbounds[0].Enabled = false
	s.Inbounds[0].Target = "missing"
	if e := validateOutboundMonitoring(s, p); e != nil {
		t.Fatal("disabled inbound should be allowed", e)
	}
}

func TestTunGuardRejectsIPv6AndManagedRoutes(t *testing.T) {
	p := []Profile{{ID: "ok", Enabled: true}}
	base := ManagedInbound{ID: "tun", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "ok", Address: "172.31.250.1/30"}
	for name, modify := range map[string]func(*ManagedInbound){
		"ipv6":          func(v *ManagedInbound) { v.Address += " , fd00::1/126" },
		"auto_route":    func(v *ManagedInbound) { v.AutoRoute = true },
		"auto_redirect": func(v *ManagedInbound) { v.AutoRedirect = true },
		"strict_route":  func(v *ManagedInbound) { v.StrictRoute = true },
	} {
		t.Run(name, func(t *testing.T) {
			v := base
			modify(&v)
			s := DefaultSettings()
			s.Inbounds = []ManagedInbound{v}
			if validateOutboundMonitoring(s, p) == nil {
				t.Fatal("unsafe config accepted")
			}
		})
	}
}

func TestProbeCadence(t *testing.T) {
	m := &tunMonitor{entries: map[string]*tunMonitorEntry{}}
	now := time.Now()
	if !m.probeDue("in", now) {
		t.Fatal("new input must be checked")
	}
	// Healthy inputs are on the slow adaptive interval: no probe every cycle.
	m.entries["in"] = &tunMonitorEntry{updated: now}
	if m.probeDue("in", now.Add(tunHealthyInterval-time.Second)) {
		t.Fatal("healthy check too early")
	}
	if !m.probeDue("in", now.Add(tunHealthyInterval)) {
		t.Fatal("healthy check not due")
	}
	// An open failure streak is confirmed at the fast cadence: a real outage
	// must down the interface within seconds so the failover switch happens.
	m.entries["in"] = &tunMonitorEntry{updated: now, state: tunGuardState{failSince: now}}
	if m.probeDue("in", now.Add(tunRecoveryInterval-time.Second)) {
		t.Fatal("confirmation probe too early")
	}
	if !m.probeDue("in", now.Add(tunRecoveryInterval)) {
		t.Fatal("confirmation probe not due")
	}
	// An interface downed by the monitor is re-probed fast for recovery.
	m.entries["in"] = &tunMonitorEntry{updated: now}
	m.entries["in"].state.ownedIfindex = 3
	if m.probeDue("in", now.Add(tunRecoveryInterval-time.Second)) {
		t.Fatal("recovery check too early")
	}
	if !m.probeDue("in", now.Add(tunRecoveryInterval)) {
		t.Fatal("recovery check not due")
	}
	// After the first success the decisive restore probe is spaced one restore
	// window later; repeated down/up cycles double the window.
	m.entries["in"] = &tunMonitorEntry{updated: now, state: tunGuardState{ownedIfindex: 3, successSince: now}}
	if m.probeDue("in", now.Add(tunRestoreWindow-time.Second)) {
		t.Fatal("restore probe too early")
	}
	if !m.probeDue("in", now.Add(tunRestoreWindow)) {
		t.Fatal("restore probe not due")
	}
	m.entries["in"].flapLevel = 2
	if m.probeDue("in", now.Add(4*tunRestoreWindow-time.Second)) {
		t.Fatal("escalated restore probe too early")
	}
	if !m.probeDue("in", now.Add(4*tunRestoreWindow)) {
		t.Fatal("escalated restore probe not due")
	}
	if escalatedWindow(tunRestoreWindow, 100) != tunEscalationMax {
		t.Fatal("escalation not capped")
	}
	if tunMonitorInterval != 3*time.Second || tunRecoveryInterval != 3*time.Second {
		t.Fatal("bad timing")
	}
	if tunHealthyInterval < 4*time.Second || tunRestoreWindow < 2*tunRecoveryInterval {
		t.Fatal("probe pacing too aggressive")
	}
	if tunRestoreWindow > 15*time.Second {
		t.Fatal("restore window too slow for failback")
	}
}
