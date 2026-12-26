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
	"sync/atomic"
	"testing"
	"time"
)

// Opt-in local integration: no router, external network or real user settings.
func TestTunGuardRealProbeVLESS(t *testing.T) {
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
	var site1, site2 atomic.Int32
	site1.Store(204)
	site2.Store(204)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/second" {
			w.WriteHeader(int(site2.Load()))
		} else {
			w.WriteHeader(int(site1.Load()))
		}
	}))
	defer server.Close()
	uuid := "00000000-0000-4000-8000-000000000001"
	config := map[string]interface{}{"log": map[string]interface{}{"level": "warn"}, "inbounds": []interface{}{map[string]interface{}{"type": "vless", "tag": "in", "listen": "127.0.0.1", "listen_port": port, "users": []interface{}{map[string]string{"uuid": uuid}}}}, "outbounds": []interface{}{map[string]string{"type": "direct", "tag": "direct"}}}
	dir := t.TempDir()
	b, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "server.json")
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	var cmd *exec.Cmd
	start := func() {
		cmd = exec.Command(core, "run", "-c", path)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 50; i++ {
			c, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
			if e == nil {
				c.Close()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal("server failed to start")
	}
	stop := func() {
		if cmd != nil && cmd.Process != nil {
			cmd.Process.Kill()
			cmd.Wait()
			cmd = nil
		}
	}
	defer stop()
	p := Profile{ID: "test-vless", Name: "test", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: port, UUID: uuid, Security: "none", Network: "tcp"}}
	settings := DefaultSettings()
	settings.CorePath = core
	settings.ConfigDir = dir
	settings.TestURL = server.URL
	settings.TestURL2 = server.URL + "/second"
	start()
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardSuccess {
		t.Fatalf("live server: %v", got)
	}
	site1.Store(503)
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardSuccess {
		t.Fatalf("first failed, second healthy: %v", got)
	}
	site1.Store(204)
	site2.Store(503)
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardSuccess {
		t.Fatalf("second failed, first healthy: %v", got)
	}
	site1.Store(503)
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardFailure {
		t.Fatalf("both failed: %v", got)
	}
	site1.Store(204)
	site2.Store(503)
	manual, err := (&Runner{}).Test(settings, []Profile{p}, p.ID)
	if err != nil || manual["ok"] != true {
		t.Fatalf("manual mixed result: %v %#v", err, manual)
	}
	results, ok := manual["probes"].([]endpointProbeResult)
	if !ok || len(results) != 2 {
		t.Fatalf("manual must show both: %#v", manual)
	}
	site2.Store(204)
	stop()
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardFailure {
		t.Fatalf("stopped server: %v", got)
	}
	start()
	if got := tunGuardProbe(context.Background(), settings, []Profile{p}, p.ID, tunGuardRealProbe); got != tunGuardSuccess {
		t.Fatalf("restored server: %v", got)
	}
}
