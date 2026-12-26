package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOwnedListeningPorts(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	ports, known := ownedListeningPorts(os.Getpid())
	if !known || !ports[port] {
		t.Fatalf("port %d not detected, known=%v ports=%v", port, known, ports)
	}
}
func TestInterfaceTrafficRejectsPath(t *testing.T) {
	if _, _, ok := interfaceTraffic("../lo"); ok {
		t.Fatal("path accepted")
	}
	if _, _, ok := interfaceTraffic("lo"); !ok {
		t.Skip("loopback statistics unavailable")
	}
}

func TestTunFDNamesConservative(t *testing.T) {
	root := t.TempDir()
	pidDir := filepath.Join(root, "123")
	for _, p := range []string{"self/ns", "123/ns", "123/fd", "123/fdinfo"} {
		if err := os.MkdirAll(filepath.Join(root, p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ns := filepath.Join(root, "nsfile")
	if err := os.WriteFile(ns, []byte("same netns"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ns, filepath.Join(root, "self/ns/net")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ns, filepath.Join(pidDir, "ns/net")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/net/tun", filepath.Join(pidDir, "fd/4")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pidDir, "fdinfo/4"), []byte("pos:\t0\nflags:\t02\niff:\ttun0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := tunFDNames(root, 123); !got["tun0"] || len(got) != 1 {
		t.Fatalf("fdinfo: %v", got)
	}
	// Old kernels do not expose iff; do not infer either ownership or mismatch.
	if err := os.WriteFile(filepath.Join(pidDir, "fdinfo/4"), []byte("pos:\t0\nflags:\t02\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := tunFDNames(root, 123); len(got) != 0 {
		t.Fatalf("old kernel: %v", got)
	}
	if err := os.WriteFile(filepath.Join(pidDir, "fdinfo/4"), []byte("iff:\ttun0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(pidDir, "fd/4"))
	os.Symlink("/tmp/not-tun", filepath.Join(pidDir, "fd/4"))
	if got := tunFDNames(root, 123); len(got) != 0 {
		t.Fatalf("non-tun fd accepted: %v", got)
	}
	os.Remove(filepath.Join(pidDir, "fd/4"))
	os.Symlink("/dev/net/tun", filepath.Join(pidDir, "fd/4"))
	other := filepath.Join(root, "other")
	os.WriteFile(other, []byte("other ns"), 0600)
	os.Remove(filepath.Join(pidDir, "ns/net"))
	os.Symlink(other, filepath.Join(pidDir, "ns/net"))
	if got := tunFDNames(root, 123); len(got) != 0 {
		t.Fatalf("different namespace accepted: %v", got)
	}
}
func TestTunStatusNeverConfirmsUnrelatedInterface(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	s.Inbounds = []ManagedInbound{{ID: "tun-test", Type: "tun", Enabled: true, Target: "direct", InterfaceName: "lo", Address: "172.31.250.1/30", MTU: 1500, Stack: "gvisor"}}
	store := NewStore(s.ConfigDir)
	store.Settings = s
	a := &App{store: store}
	if err := coreRunner.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	call := func() inboundObservation {
		w := httptest.NewRecorder()
		a.inboundStatus(w, httptest.NewRequest("GET", "/api/inbound-status", nil))
		var result map[string]inboundObservation
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result["tun-test"]
	}
	v := call()
	if !v.Interface || v.TunAttached || v.CountersKnown || v.Known {
		t.Fatalf("first sample: %+v", v)
	}
	v = call()
	if !v.Known || v.TunAttached {
		t.Fatalf("second sample: %+v", v)
	}
	trafficSamples.Lock()
	for k, x := range trafficSamples.values {
		x.at = time.Now().Add(-time.Minute)
		trafficSamples.values[k] = x
	}
	trafficSamples.Unlock()
	if v = call(); v.Known {
		t.Fatalf("stale sample marked known: %+v", v)
	}
}

// The panel shows traffic directions from the connected device's point of view:
// принято = what the device downloaded (core downlink), отдано = what it
// uploaded (core uplink). Verified against the real core: downloading 3 MB
// through a SOCKS inbound grows only the downlink counter.
func TestInboundCounterDirections(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	store.Settings = s
	a := &App{store: store}
	if err := coreRunner.Start(s, nil); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	running, pid, startedAt, _ := coreRunner.Running()
	if !running {
		t.Fatal("not running")
	}
	// Serve core-style statistics on a private socket and point the runner at it.
	dir := t.TempDir()
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"version":1,"stat":[{"name":"inbound>>>test>>>traffic>>>uplink","value":111},{"name":"inbound>>>test>>>traffic>>>downlink","value":999}]}`)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	coreRunner.mu.Lock()
	coreRunner.statsPath = sock
	coreRunner.mu.Unlock()
	if got := coreRunner.statsSocket(pid, startedAt); got != sock {
		t.Fatal("stats socket not wired:", got)
	}
	w := httptest.NewRecorder()
	a.inboundStatus(w, httptest.NewRequest("GET", "/api/inbound-status", nil))
	var result map[string]inboundObservation
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	v := result["test"]
	if !v.CountersKnown || v.Download != 999 || v.Upload != 111 {
		t.Fatalf("directions swapped: %+v", v)
	}
}
