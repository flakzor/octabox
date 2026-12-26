package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestT2SGuardNetworkNamespaceRecovery(t *testing.T) {
	if os.Getenv("SBX_T2S_NETNS_TEST") != "1" {
		t.Skip("requires disposable network namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	host := os.Getenv("SBX_T2S_HOST_NETNS")
	if host == "" || self == host || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}

	cmd := func(args ...string) {
		t.Helper()
		if b, e := exec.Command("ip", args...).CombinedOutput(); e != nil {
			t.Fatalf("ip %v: %v %s", args, e, b)
		}
	}
	cmd("link", "add", "t2s0", "type", "dummy")
	defer cmd("link", "delete", "t2s0")
	cmd("addr", "add", "172.20.12.1/32", "dev", "t2s0")
	cmd("link", "set", "t2s0", "up")
	app, m, cleanup := guardTestApp(t, "socks", "")
	defer cleanup()
	app.store.Settings.Inbounds[0].MonitorInterface = "t2s0"
	coreRunner.activeSettings = cloneJSON(app.store.Settings)
	success := false
	probe := func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": success, "httpCode": 0}, nil
	}
	m.probe = probe
	isUp := func() bool {
		iface, e := net.InterfaceByName("t2s0")
		if e != nil {
			t.Fatal(e)
		}
		return iface.Flags&net.FlagUp != 0
	}
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("three failures did not disable interface")
	}
	j, e := t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 1 {
		t.Fatalf("journal: %#v %v", j, e)
	}
	// Simulate a panel restart: in-memory state is gone, journal persists.
	m = newTunMonitor(app)
	m.probe = probe
	success = true
	m.check(context.Background(), "in")
	if isUp() {
		t.Fatal("recovered too early")
	}
	m.check(context.Background(), "in")
	if !isUp() {
		t.Fatal("restart recovery failed")
	}
	j, e = t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 0 {
		t.Fatalf("journal not cleared %#v %v", j, e)
	}
	// A pre-existing manually downed link must never be claimed or restored.
	cmd("link", "set", "t2s0", "down")
	m = newTunMonitor(app)
	m.probe = probe
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("manually disabled interface was enabled")
	}
	j, e = t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 0 {
		t.Fatalf("manual down incorrectly recorded %#v %v", j, e)
	}
	cmd("link", "set", "t2s0", "up")
	iface, e := net.InterfaceByName("t2s0")
	if e != nil {
		t.Fatal(e)
	}
	addresses, e := iface.Addrs()
	if e != nil || len(addresses) == 0 {
		t.Fatalf("IPv4 lost after down/up: %v %v", addresses, e)
	}
	// Failed UP must retain ownership for retry, not claim recovery.
	success = false
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("failed to prepare retry test")
	}
	realChange := m.change
	m.change = func(_ string, _ int, up bool) error {
		if up {
			return errors.New("injected failure")
		}
		return errors.New("unexpected down")
	}
	success = true
	m.check(context.Background(), "in")
	m.check(context.Background(), "in")
	if isUp() {
		t.Fatal("failure unexpectedly restored link")
	}
	j, e = t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 1 {
		t.Fatalf("failure lost ownership %#v %v", j, e)
	}
	m.change = realChange
	m.check(context.Background(), "in")
	if !isUp() {
		t.Fatal("failed UP was not retried")
	}
	// Disable monitoring while it owns the down interface, then restart the panel.
	success = false
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("second disable failed")
	}
	app.store.Settings.Inbounds[0].MonitorOutbound = false
	m = newTunMonitor(app)
	m.cycle(context.Background())
	if !isUp() {
		t.Fatal("disabled control did not restore after restart")
	}
	j, e = t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 0 {
		t.Fatalf("journal not cleared after disable %#v %v", j, e)
	}
}

func TestT2SGuardRejectsConflictingSettings(t *testing.T) {
	p := Profile{ID: "out", Enabled: true}
	valid := ManagedInbound{ID: "one", Type: "socks", Enabled: true, MonitorOutbound: true, Target: "out", MonitorInterface: "t2s0"}
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{valid}
	if err := validateOutboundMonitoring(s, []Profile{p}); err != nil {
		t.Fatal(err)
	}
	bad := valid
	bad.ID = "two"
	s.Inbounds = append(s.Inbounds, bad)
	if err := validateOutboundMonitoring(s, []Profile{p}); err == nil {
		t.Fatal("duplicate interface accepted")
	}
	s.Inbounds = []ManagedInbound{valid}
	s.Inbounds[0].MonitorInterface = "eth0"
	if err := validateOutboundMonitoring(s, []Profile{p}); err == nil {
		t.Fatal("non-t2s interface accepted")
	}
}

// This uses a real temporary sing-box probe and VLESS server. The t2s0 name is
// a dummy link: it is not a Keenetic or hev-socks5-tunnel integration test.
func TestT2SGuardRealOutbound(t *testing.T) {
	core := os.Getenv("SBX_T2S_TEST_CORE")
	if core == "" || os.Getenv("SBX_T2S_NETNS_TEST") != "1" {
		t.Skip("requires test core and isolated namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil || self == os.Getenv("SBX_T2S_HOST_NETNS") || os.Getenv("SBX_T2S_HOST_NETNS") == "" || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	ip := func(a ...string) {
		t.Helper()
		if b, e := exec.Command("ip", a...).CombinedOutput(); e != nil {
			t.Fatalf("ip %v: %v %s", a, e, b)
		}
	}
	ip("link", "set", "lo", "up")
	ip("link", "add", "t2s0", "type", "dummy")
	defer ip("link", "del", "t2s0")
	ip("link", "set", "t2s0", "up")
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	httpd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer httpd.Close()
	app, m, cleanup := guardTestApp(t, "socks", "")
	defer cleanup()
	in := &app.store.Settings.Inbounds[0]
	in.MonitorInterface = "t2s0"
	autoReal := os.Getenv("SBX_T2S_AUTO_REAL") == "1"
	var autoDiscovery func(ManagedInbound) (string, error)
	configDir := ""
	if autoReal {
		in.MonitorInterface = ""
		in.MonitorAuto = true
		in.Listen = "127.0.0.1"
		in.Port = 10800
		configDir = t.TempDir()
		cfg := []byte("tunnel:\n  name: t2s0\nsocks5:\n  port: 10800\n  address: 127.0.0.1\n")
		if err := os.WriteFile(filepath.Join(configDir, "proxy-cfg-t2s0"), cfg, 0600); err != nil {
			t.Fatal(err)
		}
		autoDiscovery = func(in ManagedInbound) (string, error) {
			return t2sDiscoverFromDir(in, configDir, map[string]bool{"proxy-cfg-t2s0": true}, nil)
		}
		m.discover = autoDiscovery
	}
	app.store.Settings.TestURL = httpd.URL
	app.store.Settings.TestURL2 = httpd.URL + "/second"
	app.store.Settings.CorePath = core
	app.store.Settings.ConfigDir = app.store.dir
	p := &app.store.Profiles[0]
	p.VLESS.Port = port
	p.VLESS.Security = "none"
	p.VLESS.Network = "tcp"
	coreRunner.activeSettings = cloneJSON(app.store.Settings)
	coreRunner.activeProfiles = cloneJSON(app.store.Profiles)
	cfg := map[string]interface{}{"log": map[string]string{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "vless", "listen": "127.0.0.1", "listen_port": port, "users": []interface{}{map[string]string{"uuid": p.VLESS.UUID}}}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}}
	b, _ := json.Marshal(cfg)
	config := filepath.Join(app.store.dir, "server.json")
	if e = os.WriteFile(config, b, 0600); e != nil {
		t.Fatal(e)
	}
	// A separate live main core provides an actual PID to protect.
	mainBind := "127.0.0.1:0"
	if autoReal {
		mainBind = "127.0.0.1:10800"
	}
	mainListener, err := net.Listen("tcp", mainBind)
	if err != nil {
		t.Fatal(err)
	}
	mainPort := mainListener.Addr().(*net.TCPAddr).Port
	mainListener.Close()
	mainConfig := map[string]interface{}{"log": map[string]string{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "socks", "listen": "127.0.0.1", "listen_port": mainPort}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}}
	mainBytes, _ := json.Marshal(mainConfig)
	mainPath := filepath.Join(app.store.dir, "main.json")
	if err = os.WriteFile(mainPath, mainBytes, 0600); err != nil {
		t.Fatal(err)
	}
	mainCore := exec.Command(core, "run", "-c", mainPath)
	mainCore.Stderr = os.Stderr
	if err = mainCore.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { mainCore.Process.Kill(); mainCore.Wait() }()
	coreRunner.cmd = mainCore
	pid := mainCore.Process.Pid
	checkUp := func(want bool) {
		t.Helper()
		i, e := net.InterfaceByName("t2s0")
		if e != nil || (i.Flags&net.FlagUp != 0) != want {
			t.Fatalf("link want up=%v, iface=%v err=%v", want, i, e)
		}
	}
	// No server: confirmed real outbound failure causes DOWN.
	scheduled := os.Getenv("SBX_T2S_SCHEDULER") == "1"
	waitLink := func(want bool, timeout time.Duration) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			i, e := net.InterfaceByName("t2s0")
			if e == nil && (i.Flags&net.FlagUp != 0) == want {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("scheduler timed out waiting up=%v", want)
	}
	if scheduled {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { m.run(ctx); close(done) }()
		waitLink(false, 100*time.Second)
		cancel()
		<-done
	} else {
		for i := 0; i < 3; i++ {
			m.check(context.Background(), "in")
		}
	}
	checkUp(false)
	server := exec.Command(core, "run", "-c", config)
	server.Stderr = os.Stderr
	if e = server.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	for i := 0; i < 100; i++ {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			c.Close()
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	// New monitor simulates restarting the panel and loading its journal.
	if autoReal {
		if err := os.Remove(filepath.Join(configDir, "proxy-cfg-t2s0")); err != nil {
			t.Fatal(err)
		}
	}
	m = newTunMonitor(app)
	if autoReal {
		m.discover = autoDiscovery
	}
	if scheduled {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { m.run(ctx); close(done) }()
		waitLink(true, 60*time.Second)
		cancel()
		<-done
	} else {
		m.check(context.Background(), "in")
		checkUp(false)
		m.check(context.Background(), "in")
	}
	checkUp(true)
	if coreRunner.cmd.Process.Pid != pid || mainCore.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("main core process changed")
	}
}

func TestT2SAutoDiscoveryNetworkNamespaceRecovery(t *testing.T) {
	if os.Getenv("SBX_T2S_NETNS_TEST") != "1" {
		t.Skip("requires disposable network namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil || os.Getenv("SBX_T2S_HOST_NETNS") == "" || self == os.Getenv("SBX_T2S_HOST_NETNS") || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	ip := func(a ...string) {
		t.Helper()
		if b, e := exec.Command("ip", a...).CombinedOutput(); e != nil {
			t.Fatalf("ip %v: %v %s", a, e, b)
		}
	}
	ip("link", "add", "t2s0", "type", "dummy")
	defer ip("link", "del", "t2s0")
	ip("link", "set", "t2s0", "up")
	app, m, cleanup := guardTestApp(t, "socks", "")
	defer cleanup()
	app.store.Settings.Inbounds[0].MonitorAuto = true
	app.store.Settings.Inbounds[0].Listen = "127.0.0.1"
	app.store.Settings.Inbounds[0].Port = 10800
	coreRunner.activeSettings = cloneJSON(app.store.Settings)
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "proxy-cfg-t2s0")
	conf := []byte("tunnel:\n  name: t2s0\nsocks5:\n  port: 10800\n  address: 127.0.0.1\n")
	if err := os.WriteFile(configPath, conf, 0600); err != nil {
		t.Fatal(err)
	}
	discover := func(in ManagedInbound) (string, error) {
		return t2sDiscoverFromDir(in, configDir, map[string]bool{"proxy-cfg-t2s0": true}, nil)
	}
	m.discover = discover
	success := false
	probe := func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": success, "httpCode": 0}, nil
	}
	m.probe = probe
	isUp := func() bool {
		i, e := net.InterfaceByName("t2s0")
		if e != nil {
			t.Fatal(e)
		}
		return i.Flags&net.FlagUp != 0
	}
	for n := 0; n < 3; n++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("auto did not switch down")
	}
	j, e := t2sJournalRead(app.store.dir)
	if e != nil || len(j.Records) != 1 || j.Records[0].AutoKey == "" {
		t.Fatalf("auto journal %#v %v", j, e)
	}
	// Runtime config disappears while link is down and monitor restarts.
	if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	m = newTunMonitor(app)
	m.discover = discover
	m.probe = probe
	success = true
	m.check(context.Background(), "in")
	if isUp() {
		t.Fatal("too early")
	}
	m.check(context.Background(), "in")
	if !isUp() {
		t.Fatal("journal recovery failed")
	}
	// While config is unavailable, there can be no new automatic DOWN.
	success = false
	for n := 0; n < 3; n++ {
		m.check(context.Background(), "in")
	}
	if !isUp() {
		t.Fatal("changed interface without discovery")
	}
	// A settings change while down restores the old owned link before retargeting.
	if err := os.WriteFile(configPath, conf, 0600); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 3; n++ {
		m.check(context.Background(), "in")
	}
	if isUp() {
		t.Fatal("second down failed")
	}
	app.store.Settings.Inbounds[0].Port = 10801
	m.cycle(context.Background())
	if !isUp() {
		t.Fatal("old interface not restored after endpoint change")
	}
}
