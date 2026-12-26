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

func TestTunMonitorRealCoreEndToEnd(t *testing.T) {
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
	tunConfig := put("tun.json", map[string]interface{}{"log": map[string]string{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "tun", "tag": "in", "interface_name": "sbxe2e0", "address": []string{"172.31.250.1/30"}, "auto_route": false, "stack": "system"}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}})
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
	p := Profile{ID: "out", Name: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: port, UUID: uuid, Security: "none", Network: "tcp"}}
	in := ManagedInbound{ID: "in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: p.ID, InterfaceName: "sbxe2e0", Address: "172.31.250.1/30"}
	settings := DefaultSettings()
	settings.Inbounds = []ManagedInbound{in}
	settings.TestURL = httpd.URL
	settings.TestURL2 = httpd.URL + "/second"
	settings.CorePath = core
	settings.ConfigDir = dir
	st := NewStore(dir)
	st.Settings = settings
	st.Profiles = []Profile{p}
	coreRunner = &Runner{cmd: mainCore, startedAt: time.Now(), activeSettings: cloneJSON(settings), activeProfiles: []Profile{p}}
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
	m.check(context.Background(), "in")
	if !up() {
		t.Fatal("healthy inbound down")
	}
	stop()
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("failed outbound did not down interface", m.statuses())
	}
	journal, err := tunRecoveryRead(app.store.dir)
	if err != nil || len(journal.Records) != 1 {
		t.Fatalf("missing TUN journal: %#v %v", journal, err)
	}
	// Reconstruct the monitor; the Runner still owns the same live core.
	m = newTunMonitor(app)
	start()
	for i := 0; i < 2; i++ {
		m.check(context.Background(), "in")
	}
	if !up() {
		t.Fatal("recovered outbound did not restore interface", m.statuses())
	}
	if coreRunner.cmd.Process.Pid != pid {
		t.Fatal("main core restarted")
	}
	journal, err = tunRecoveryRead(app.store.dir)
	if err != nil || len(journal.Records) != 0 {
		t.Fatalf("journal not cleared: %#v %v", journal, err)
	}
}

func TestTunMonitorRealSchedulerEndToEnd(t *testing.T) {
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
	tunConfig := put("tun.json", map[string]interface{}{"log": map[string]string{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "tun", "tag": "in", "interface_name": "sbxe2e0", "address": []string{"172.31.250.1/30"}, "auto_route": false, "stack": "system"}}, "outbounds": []interface{}{map[string]string{"type": "direct"}}})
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
	p := Profile{ID: "out", Name: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: port, UUID: uuid, Security: "none", Network: "tcp"}}
	in := ManagedInbound{ID: "in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: p.ID, InterfaceName: "sbxe2e0", Address: "172.31.250.1/30"}
	settings := DefaultSettings()
	settings.Inbounds = []ManagedInbound{in}
	settings.TestURL = httpd.URL
	settings.TestURL2 = httpd.URL + "/second"
	settings.CorePath = core
	settings.ConfigDir = dir
	st := NewStore(dir)
	st.Settings = settings
	st.Profiles = []Profile{p}
	coreRunner = &Runner{cmd: mainCore, startedAt: time.Now(), activeSettings: cloneJSON(settings), activeProfiles: []Profile{p}}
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
	wait("initial healthy probe", func() bool { return m.statuses()["in"] == "доступен" }, 20*time.Second)
	if !up() {
		t.Fatal("healthy inbound down")
	}
	failedAt := time.Now()
	stop()
	wait("automatic down", func() bool { return !up() }, 75*time.Second)
	t.Logf("instant-refusal TUN failover detection: %v", time.Since(failedAt))
	recoveredAt := time.Now()
	start()
	wait("automatic recovery", up, 80*time.Second)
	t.Logf("TUN recovery after outbound restart: %v", time.Since(recoveredAt))
	if coreRunner.cmd.Process.Pid != pid {
		t.Fatal("main core restarted")
	}
}
