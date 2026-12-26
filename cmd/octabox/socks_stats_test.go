package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatsRuntimeConfigPrivate(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "one", Type: "socks", Enabled: true, Target: "direct", Listen: "127.0.0.1", Port: 12345}}
	s.ClashAPIListen = "127.0.0.1:9099"
	s.ClashAPISecret = "secret"
	p, d, sock, err := writeStatsRuntimeConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	st, err := os.Stat(d)
	if err != nil || st.Mode().Perm() != 0700 {
		t.Fatalf("directory: %v %v", st, err)
	}
	st, err = os.Stat(p)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("file: %v %v", st, err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]interface{}
	if err = json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	exp := cfg["experimental"].(map[string]interface{})
	if exp["clash_api"] == nil || exp["v2ray_api"] == nil || filepath.Dir(sock) != d {
		t.Fatalf("experimental config lost: %v", exp)
	}
}
func TestReadSocksStats(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"version":1,"stat":[{"name":"inbound>>>a>>>traffic>>>uplink","value":42},{"name":"inbound>>>b>>>traffic>>>downlink","value":13}]}`
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })}
	go srv.Serve(ln)
	defer srv.Close()
	got, err := readSocksStats(path, map[string]bool{"a": true, "b": true, "c": true})
	if err != nil || got["a"].up != 42 || got["b"].down != 13 || got["c"] != (socksCounters{}) {
		t.Fatalf("%v %v", got, err)
	}
	// Separate server avoids racing the handler's response body.
	srv.Close()
	ln, err = net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"version":1,"stat":[{"name":"inbound>>>a>>>traffic>>>uplink","value":-1}]}`)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	if _, err = readSocksStats(path, map[string]bool{"a": true}); err == nil {
		t.Fatal("negative counter accepted")
	}
}

// Real integration test is opt-in because it requires the ARM64 test core and qemu.
func TestStatsRunnerIntegration(t *testing.T) {
	core := os.Getenv("SBX_STATS_TEST_CORE")
	if core == "" {
		t.Skip("no instrumented core specified")
	}
	d := t.TempDir()
	wrapper := filepath.Join(d, "core")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec qemu-aarch64 "+core+" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	s := DefaultSettings()
	s.CorePath = wrapper
	s.ConfigDir = d
	s.LogFile = filepath.Join(d, "log")
	s.CorePidFile = ""
	s.Inbounds = []ManagedInbound{{ID: "one", Type: "socks", Enabled: true, Target: "direct", Listen: "127.0.0.1", Port: port}}
	r := coreRunner
	if err := r.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	running, pid, started, _ := r.Running()
	if !running {
		t.Fatal("not running")
	}
	sock := r.statsSocket(pid, started)
	if sock == "" {
		t.Fatal("stats socket absent")
	}
	var c map[string]socksCounters
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		c, err = readSocksStats(sock, map[string]bool{"one": true})
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil || c["one"] != (socksCounters{}) {
		t.Fatalf("initial %v %v", c, err)
	}
	store := NewStore(d)
	store.Settings = s
	app := &App{store: store}
	status := func() inboundObservation {
		w := httptest.NewRecorder()
		app.inboundStatus(w, httptest.NewRequest("GET", "/api/inbound-status", nil))
		var result map[string]inboundObservation
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result["one"]
	}
	if v := status(); v.Known {
		t.Fatal("first sample must be unknown", v)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "stats end to end") }))
	defer server.Close()
	addr := server.Listener.Addr().(*net.TCPAddr)
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	conn.Write([]byte{5, 1, 0})
	buf := make([]byte, 2)
	if _, err = io.ReadFull(conn, buf); err != nil || buf[1] != 0 {
		t.Fatalf("socks greeting %v %v", buf, err)
	}
	conn.Write([]byte{5, 1, 0, 1, 127, 0, 0, 1, byte(addr.Port >> 8), byte(addr.Port)})
	buf = make([]byte, 10)
	if _, err = io.ReadFull(conn, buf); err != nil || buf[1] != 0 {
		t.Fatalf("socks connect %v %v", buf, err)
	}
	fmt.Fprint(conn, "GET / HTTP/1.0\r\nHost: localhost\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	c, err = readSocksStats(sock, map[string]bool{"one": true})
	if err != nil || c["one"].up == 0 || c["one"].down == 0 {
		t.Fatalf("traffic %v %v", c, err)
	}
	if v := status(); !v.Known || !v.Traffic || v.Download == 0 || v.Upload == 0 {
		t.Fatalf("panel traffic status: %+v", v)
	}
	if err = os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	if v := status(); v.Known {
		t.Fatalf("failed API should be unknown: %+v", v)
	}
	if conn2, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err != nil {
		t.Fatal("SOCKS unavailable after stats failure:", err)
	} else {
		conn2.Close()
	}
	if err = r.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Dir(sock)); !os.IsNotExist(err) {
		t.Fatalf("private directory not removed: %v", err)
	}
}

func TestOldCoreFallsBackWithoutStats(t *testing.T) {
	core := os.Getenv("SBX_OLD_TEST_CORE")
	if core == "" {
		t.Skip("no old core specified")
	}
	d := t.TempDir()
	wrapper := filepath.Join(d, "core")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec qemu-aarch64 "+core+" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	s := DefaultSettings()
	s.CorePath = wrapper
	s.ConfigDir = d
	s.LogFile = filepath.Join(d, "log")
	s.CorePidFile = ""
	s.Inbounds = []ManagedInbound{{ID: "one", Type: "socks", Enabled: true, Target: "direct", Listen: "127.0.0.1", Port: port}}
	r := &Runner{}
	if err := r.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	running, pid, started, _ := r.Running()
	if !running || r.statsSocket(pid, started) != "" {
		t.Fatal("old core did not fall back")
	}
	var c net.Conn
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		c, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	c.Write([]byte{5, 1, 0})
	b := make([]byte, 2)
	if _, err = io.ReadFull(c, b); err != nil || b[1] != 0 {
		t.Fatalf("SOCKS handshake: %v %v", b, err)
	}
}
