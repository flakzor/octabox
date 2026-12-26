package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Integration test of the actual panel process and the init-script's
// stop-orphan-core operation. It must never run in the host namespace.
func TestGroupTunPanelProcessRestart(t *testing.T) {
	panel, core := os.Getenv("SBX_TEST_PANEL"), os.Getenv("SBX_GUARD_TEST_CORE")
	if panel == "" || core == "" || os.Getenv("SBX_GUARD_NETNS_TEST") != "1" {
		t.Skip("requires panel, core and disposable network namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	host, e := os.Readlink("/proc/1/ns/net")
	if e != nil || self == host || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	if b, e := exec.Command("ip", "link", "set", "lo", "up").CombinedOutput(); e != nil {
		t.Fatalf("loopback %v %s", e, b)
	}
	httpd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer httpd.Close()
	dir := t.TempDir()
	s := DefaultSettings()
	s.AutoStart = true
	s.ConfigDir = dir
	s.CorePath = core
	s.LogFile = filepath.Join(dir, "log")
	s.CorePidFile = filepath.Join(dir, "core.pid")
	s.TestURL = httpd.URL
	s.TestURL2 = httpd.URL + "/second"
	s.Inbounds = []ManagedInbound{{ID: "restart-in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "group:g", InterfaceName: "sbxrestart0", Address: "172.31.249.1/30", MTU: 1500, Stack: "system"}}
	profiles := []Profile{{ID: "out", Name: "test", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 19998, UUID: "00000000-0000-4000-8000-000000000001", Security: "none", Network: "tcp"}}}
	p2 := cloneJSON(profiles[0])
	p2.ID = "out2"
	p2.Name = "second"
	p2.VLESS.Port = 19999
	profiles = append(profiles, p2)
	s.Groups = []FallbackGroup{{ID: "g", Name: "group", Type: "fallback", Profiles: []string{"out", "out2"}}}
	put := func(name string, v any) {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	put("settings.json", s)
	put("profiles.json", profiles)
	var panelCmd *exec.Cmd
	dump := func() string { b, _ := os.ReadFile(s.LogFile); return string(b) }
	start := func() {
		t.Helper()
		panelCmd = exec.Command(panel, "-config-dir", dir, "-listen", "127.0.0.1:0")
		panelCmd.Stdout = os.Stderr
		panelCmd.Stderr = os.Stderr
		if e := panelCmd.Start(); e != nil {
			t.Fatal(e)
		}
	}
	defer func() {
		if panelCmd != nil && panelCmd.Process != nil {
			panelCmd.Process.Kill()
			panelCmd.Wait()
		}
		exec.Command(panel, "-config-dir", dir, "-stop-orphan-core").Run()
	}()
	wait := func(desc string, f func() bool) {
		t.Helper()
		until := time.Now().Add(20 * time.Second)
		for time.Now().Before(until) {
			if f() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s; log: %s", desc, dump())
	}
	pid := func() int {
		b, e := os.ReadFile(s.CorePidFile)
		if e != nil {
			return 0
		}
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return n
	}
	down := func() int {
		t.Helper()
		wait("TUN and core PID", func() bool { _, e := net.InterfaceByName("sbxrestart0"); return e == nil && pid() > 1 })
		p := pid()
		iface, e := net.InterfaceByName("sbxrestart0")
		if e != nil {
			t.Fatal(e)
		}
		identity, e := identifyCore(p)
		if e != nil {
			t.Fatal(e)
		}
		if e = tunRecoveryOwner(p, iface.Name); e != nil {
			t.Fatal(e)
		}
		sig, err := tunRecoverySignature(s.Inbounds[0], s, profiles)
		if err != nil {
			t.Fatal(err)
		}
		j := tunRecoveryJournal{Version: 1, Records: []tunRecoveryRecord{{InboundID: "restart-in", Name: iface.Name, Index: iface.Index, Core: identity, Signature: sig}}}
		if e = tunRecoveryWrite(dir, j); e != nil {
			t.Fatal(e)
		}
		if b, e := exec.Command("ip", "link", "set", "dev", iface.Name, "down").CombinedOutput(); e != nil {
			t.Fatalf("down %v %s", e, b)
		}
		return p
	}
	verifyNew := func(old int) {
		t.Helper()
		var first time.Time
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			i, e := net.InterfaceByName("sbxrestart0")
			current := pid()
			if e == nil && current > 1 && current != old {
				if first.IsZero() {
					first = time.Now()
				}
				j, je := tunRecoveryRead(dir)
				if i.Flags&net.FlagUp == 0 && je == nil && len(j.Records) == 1 && j.Records[0].Core.PID == current && !j.Records[0].Pending {
					t.Logf("new TUN first observed to DOWN: %s", time.Since(first))
					if time.Since(first) > 5*time.Second {
						t.Fatal("DOWN transfer took more than five seconds")
					}
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("replacement TUN not transferred; log: %s", dump())
	}
	monitorDownOnly := func() func() {
		t.Helper()
		if os.Getenv("SBX_TEST_CAPTURE_DOWN") != "1" {
			return func() {}
		}
		path := filepath.Join(dir, "link-events.log")
		out, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command("stdbuf", "-oL", "ip", "monitor", "link")
		cmd.Stdout = out
		cmd.Stderr = os.Stderr
		if e = cmd.Start(); e != nil {
			t.Fatal(e)
		}
		time.Sleep(100 * time.Millisecond)
		return func() {
			t.Helper()
			time.Sleep(100 * time.Millisecond)
			cmd.Process.Kill()
			cmd.Wait()
			out.Close()
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			seen := false
			for _, line := range strings.Split(string(data), "\n") {
				if !strings.Contains(line, "sbxrestart0:") {
					continue
				}
				seen = true
				a := strings.IndexByte(line, '<')
				b := strings.IndexByte(line, '>')
				if a >= 0 && b > a {
					for _, flag := range strings.Split(line[a+1:b], ",") {
						if flag == "UP" {
							t.Fatalf("unexpected UP event: %s", line)
						}
					}
				}
			}
			if !seen {
				t.Fatal("no TUN events captured")
			}
		}
	}
	start()
	wait("initial TUN and core PID", func() bool {
		i, e := net.InterfaceByName("sbxrestart0")
		return e == nil && i.Flags&net.FlagUp != 0 && pid() > 1
	})
	old := pid()
	// The monitor waits between cycles and must perform both
	// failures, durable ownership recording and link-down itself.
	deadline := time.Now().Add(125 * time.Second)
	for time.Now().Before(deadline) {
		iface, err := net.InterfaceByName("sbxrestart0")
		if err == nil && iface.Flags&net.FlagUp == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	iface, err := net.InterfaceByName("sbxrestart0")
	if err != nil || iface.Flags&net.FlagUp != 0 {
		t.Fatalf("automatic DOWN not achieved: %v; %s", err, dump())
	}
	j, err := tunRecoveryRead(dir)
	if err != nil || len(j.Records) != 1 || j.Records[0].Core.PID != old {
		t.Fatalf("automatic journal missing: %#v %v", j, err)
	}
	if e := panelCmd.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	if e := panelCmd.Wait(); e != nil {
		t.Fatalf("panel graceful exit: %v; %s", e, dump())
	}
	panelCmd = nil
	wait("old TUN removal", func() bool { _, e := net.InterfaceByName("sbxrestart0"); return e != nil })
	stopMonitor := monitorDownOnly()
	start()
	verifyNew(old)
	stopMonitor()
	replacementPID := pid()
	// The DOWN intent must already have transferred to the new owned TUN.
	deadline = time.Now().Add(125 * time.Second)
	for time.Now().Before(deadline) {
		i, e := net.InterfaceByName("sbxrestart0")
		if e == nil && i.Flags&net.FlagUp == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	iface, err = net.InterfaceByName("sbxrestart0")
	if err != nil || iface.Flags&net.FlagUp != 0 {
		t.Fatalf("replacement TUN did not go DOWN: %v; %s", err, dump())
	}
	// Bring a real VLESS server online, with a local HTTP 204 endpoint on
	// the other end; recovery must be driven by successful outbound probes.
	serverConfig := filepath.Join(dir, "vless-server.json")
	cfg := map[string]any{"log": map[string]string{"level": "warn"}, "inbounds": []any{map[string]any{"type": "vless", "listen": "127.0.0.1", "listen_port": 19998, "users": []any{map[string]string{"uuid": "00000000-0000-4000-8000-000000000001"}}}}, "outbounds": []any{map[string]string{"type": "direct"}}}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(serverConfig, data, 0600); err != nil {
		t.Fatal(err)
	}
	server := exec.Command(core, "run", "-c", serverConfig)
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	deadline = time.Now().Add(100 * time.Second)
	for time.Now().Before(deadline) {
		i, e := net.InterfaceByName("sbxrestart0")
		if e == nil && i.Flags&net.FlagUp != 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	iface, err = net.InterfaceByName("sbxrestart0")
	if err != nil || iface.Flags&net.FlagUp == 0 {
		t.Fatalf("automatic recovery failed: %v; %s", err, dump())
	}
	if pid() != replacementPID {
		t.Fatal("core restarted during automatic DOWN/UP")
	}
	if endpoint := os.Getenv("SBX_TEST_TUN_TRAFFIC_ENDPOINT"); endpoint != "" {
		run := func(args ...string) {
			t.Helper()
			if out, e := exec.Command(args[0], args[1:]...).CombinedOutput(); e != nil {
				t.Fatalf("%v: %v %s", args, e, out)
			}
		}
		run("ip", "route", "add", "10.202.19.2/32", "dev", "sbxrestart0", "table", "100")
		run("ip", "rule", "add", "priority", "100", "uidrange", "65534-65534", "lookup", "100")
		defer exec.Command("ip", "rule", "del", "priority", "100").Run()
		run("setpriv", "--reuid", "65534", "--regid", "65534", "--clear-groups", "curl", "-fsS", "--noproxy", "", "--max-time", "8", endpoint)
		raw, e := exec.Command("ip", "-j", "-s", "link", "show", "dev", "sbxrestart0").Output()
		if e != nil {
			t.Fatal(e)
		}
		var counters []struct {
			Stats struct {
				Tx struct {
					Packets int `json:"packets"`
				} `json:"tx"`
			} `json:"stats64"`
		}
		if e = json.Unmarshal(raw, &counters); e != nil || len(counters) != 1 || counters[0].Stats.Tx.Packets < 1 {
			t.Fatalf("no packets routed through TUN: %s %v", raw, e)
		}
		t.Logf("traffic through automatically restored TUN: %d packets", counters[0].Stats.Tx.Packets)
	}
	old = down()
	if e := panelCmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = panelCmd.Wait()
	panelCmd = nil
	if _, e := identifyCore(old); e != nil {
		t.Fatalf("core did not survive panel crash: %v", e)
	}
	stop := exec.Command(panel, "-config-dir", dir, "-stop-orphan-core")
	if b, e := stop.CombinedOutput(); e != nil {
		t.Fatalf("orphan cleanup: %v %s; %s", e, b, dump())
	}
	wait("orphan TUN removal", func() bool { _, e := net.InterfaceByName("sbxrestart0"); return e != nil })
	stopMonitor = monitorDownOnly()
	start()
	verifyNew(old)
	stopMonitor()
}
