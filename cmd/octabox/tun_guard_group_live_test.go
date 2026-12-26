package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGroupMonitorRealSchedulerEndToEnd(t *testing.T) {
	for _, kind := range []string{"fallback", "urltest"} {
		t.Run(kind, func(t *testing.T) { runGroupMonitorScheduler(t, kind) })
	}
}
func runGroupMonitorScheduler(t *testing.T, kind string) {
	core := os.Getenv("SBX_GUARD_TEST_CORE")
	if core == "" || os.Getenv("SBX_GUARD_NETNS_TEST") != "1" {
		t.Skip("requires core and disposable namespace")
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
	if out, err := exec.Command("ip", "link", "set", "lo", "up").CombinedOutput(); err != nil {
		t.Fatalf("loopback: %v %s", err, out)
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	httpd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer httpd.Close()
	dir := t.TempDir()
	uuid := "00000000-0000-4000-8000-000000000001"
	put := func(name string, v interface{}) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, name)
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	serverConfig := put("server.json", map[string]interface{}{"log": map[string]string{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "vless", "listen": "127.0.0.1", "listen_port": port, "users": []interface{}{map[string]string{"uuid": uuid}}}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}})
	p := Profile{ID: "out", Name: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: port, UUID: uuid, Security: "none", Network: "tcp"}}
	in := ManagedInbound{ID: "in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "group:g", InterfaceName: "sbxe2e0", Address: "172.31.250.1/30", Stack: "system"}
	p2 := cloneJSON(p)
	p2.ID = "out2"
	p2.Name = "second dead profile"
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p2.VLESS.Port = dead.Addr().(*net.TCPAddr).Port
	dead.Close()
	settings := DefaultSettings()
	settings.Groups = []FallbackGroup{{ID: "g", Name: "group", Type: kind, Profiles: []string{"out", "out2"}}}
	settings.Inbounds = []ManagedInbound{in}
	settings.TestURL = httpd.URL
	settings.TestURL2 = httpd.URL + "/second"
	settings.CorePath = core
	settings.ConfigDir = dir
	if kind == "urltest" {
		settings.Groups[0].URL = httpd.URL
	}
	mainConfig, err := buildConfig(settings, []Profile{p, p2})
	if err != nil {
		t.Fatal(err)
	}
	tunConfig := put("tun.json", mainConfig)
	mainCore := exec.Command(core, "run", "-c", tunConfig)
	mainCore.Stderr = os.Stderr
	if e = mainCore.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { mainCore.Process.Kill(); mainCore.Wait() }()
	for i := 0; i < 100; i++ {
		if _, e = net.InterfaceByName("sbxe2e0"); e == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if e != nil {
		t.Fatal(e)
	}
	old := coreRunner
	defer func() { coreRunner = old }()

	st := NewStore(dir)
	st.Settings = settings
	st.Profiles = []Profile{p, p2}
	coreRunner = &Runner{cmd: mainCore, startedAt: time.Now(), activeSettings: cloneJSON(settings), activeProfiles: []Profile{p, p2}}
	app := &App{store: st}
	m := newTunMonitor(app)
	pid := mainCore.Process.Pid
	var server *exec.Cmd
	start := func() {
		server = exec.Command(core, "run", "-c", serverConfig)
		server.Stderr = os.Stderr
		if e := server.Start(); e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 100; i++ {
			c, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
			if e == nil {
				c.Close()
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("vless not listening")
	}
	stop := func() {
		if server != nil {
			server.Process.Kill()
			server.Wait()
			server = nil
		}
	}
	defer stop()
	up := func() bool {
		i, e := net.InterfaceByName("sbxe2e0")
		if e != nil {
			t.Fatal(e)
		}
		return i.Flags&net.FlagUp != 0
	}
	start()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx) }()
	defer func() { cancel(); <-done }()
	wait := func(label string, condition func() bool, timeout time.Duration) {
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if condition() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("%s timed out, status %v", label, m.statuses())
	}
	wait("group has one healthy member", func() bool { return m.statuses()["in"] == "доступен" }, 20*time.Second)
	if !up() {
		t.Fatal("healthy inbound down")
	}
	failedAt := time.Now()
	stop()
	wait("all group members down", func() bool { return !up() }, 75*time.Second)
	t.Logf("two-member group failover detection: %v", time.Since(failedAt))
	recoveredAt := time.Now()
	start()
	wait("one group member recovered", up, 80*time.Second)
	t.Logf("two-member group recovery: %v", time.Since(recoveredAt))
	if coreRunner.cmd.Process.Pid != pid {
		t.Fatal("main core restarted")
	}
}

// All six destinations have accepted the proxy connection but stall their HTTP
// reply well past the monitor site timeout. This exercises one wave of the
// site-timeout under QEMU.
func TestGroupProbeSixSlowTiming(t *testing.T) {
	core := os.Getenv("SBX_GUARD_TEST_CORE")
	if core == "" {
		t.Skip("set SBX_GUARD_TEST_CORE")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	httpd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(12 * time.Second):
			w.WriteHeader(204)
		}
	}))
	defer httpd.Close()
	dir := t.TempDir()
	uuid := "00000000-0000-4000-8000-000000000001"
	b, _ := json.Marshal(map[string]interface{}{"log": map[string]string{"level": "error"}, "inbounds": []interface{}{map[string]interface{}{"type": "vless", "listen": "127.0.0.1", "listen_port": port, "users": []interface{}{map[string]string{"uuid": uuid}}}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}})
	path := filepath.Join(dir, "server.json")
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	server := exec.Command(core, "run", "-c", path)
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	ready := false
	for i := 0; i < 100; i++ {
		c, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if e == nil {
			c.Close()
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("server failed")
	}
	s := DefaultSettings()
	s.CorePath = core
	s.ConfigDir = dir
	s.TestURL = httpd.URL
	s.TestURL2 = httpd.URL + "/second"
	g := FallbackGroup{ID: "g", Name: "group", Type: "fallback"}
	profiles := []Profile{}
	for i := 0; i < 6; i++ {
		id := fmt.Sprintf("vless%d", i)
		profiles = append(profiles, Profile{ID: id, Name: id, Enabled: true, Type: "vless", VLESS: &VLESSOptions{Server: "127.0.0.1", Port: port, UUID: uuid, Security: "none", Network: "tcp"}})
		g.Profiles = append(g.Profiles, id)
	}
	s.Groups = []FallbackGroup{g}
	start := time.Now()
	result := tunGuardGroupCoreProbe(context.Background(), s, profiles, "group:g")
	elapsed := time.Since(start)
	t.Logf("6 members with both sites stalling: %v (one cycle), result %v", elapsed, result)
	if result != tunGuardFailure {
		t.Fatalf("expected confirmed timeout failure: %v", result)
	}
	if elapsed > 22*time.Second {
		t.Fatalf("unexpectedly long: %v", elapsed)
	}
}
