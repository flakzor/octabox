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
	"syscall"
	"testing"
	"time"
)

func TestT2SGroupGuardRealOutbound(t *testing.T) {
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
	p2 := cloneJSON(*p)
	p2.ID = "out2"
	p2.Name = "second"
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p2.VLESS.Port = dead.Addr().(*net.TCPAddr).Port
	dead.Close()
	app.store.Profiles = append(app.store.Profiles, p2)
	p = &app.store.Profiles[0]
	in.Target = "group:g"
	app.store.Settings.Groups = []FallbackGroup{{ID: "g", Name: "group", Type: "fallback", Profiles: []string{"out", "out2"}}}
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
