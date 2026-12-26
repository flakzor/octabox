package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestRejectUnknownVLESSSecurity(t *testing.T) {
	p := Profile{Name: "test", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Security: "not-tls", Network: "tcp"}}
	if _, e := buildVLESSOutbound(p); e == nil {
		t.Fatal("unknown security silently disabled TLS")
	}
}
func TestFailedSettingsWriteDoesNotMutateMemory(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "missing"))
	before, _ := s.Snapshot()
	if e := s.UpdateSettings(func(s *Settings) { s.WebListen = "bad" }); e == nil {
		t.Fatal("expected disk error")
	}
	after, _ := s.Snapshot()
	if after.WebListen != before.WebListen {
		t.Fatal("memory changed on failed write")
	}
}
func TestMieruLegacyExportAndInvalidMTU(t *testing.T) {
	p := Profile{Name: "x", Mieru: &MieruOptions{Server: "example.com", Username: "u", Password: "p", Bindings: []MieruBinding{{Protocol: "UDP", Port: "443"}, {Protocol: "UDP", Port: "5000"}}, ActiveBinding: 1}}
	link, e := encodeMieru(&p)
	if e != nil {
		t.Fatal(e)
	}
	p2, e := parseMieru(link)
	if e != nil {
		t.Fatal(e)
	}
	o, e := buildMieruOutbound(*p2)
	if e != nil || o["server_port"] != 5000 || o["server_ports"] != nil {
		t.Fatalf("legacy changed %#v %v", o, e)
	}
	if _, e = parseMieru("mierus://user:pass@example.com?port=443&protocol=UDP&mtu=oops"); e == nil {
		t.Fatal("bad MTU accepted")
	}
}
func testFakeSettings(t *testing.T, runScript string) Settings {
	t.Helper()
	d := t.TempDir()
	path := filepath.Join(d, "core")
	code := "#!/bin/sh\nif [ \"$1\" = check ]; then grep -q '54321' \"$3\" && exit 1; exit 0; fi\n" + runScript + "\n"
	if err := os.WriteFile(path, []byte(code), 0755); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.CorePath = path
	s.ConfigDir = d
	s.LogFile = filepath.Join(d, "log")
	s.CorePidFile = ""
	s.Inbounds = []ManagedInbound{{ID: "test", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 12345, Target: "direct"}}
	return s
}
func TestRunnerRaceAndStopEscalation(t *testing.T) {
	s := testFakeSettings(t, "trap '' TERM; while :; do sleep 1; done")
	r := &Runner{}
	if e := r.Start(s, nil); e != nil {
		t.Fatal(e)
	}
	running, pid, _, _ := r.Running()
	if !running {
		t.Fatal("not running")
	}
	if e := r.Stop(); e != nil {
		t.Fatal(e)
	}
	if e := syscall.Kill(pid, 0); e == nil {
		syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("stubborn child survived stop")
	}
}
func TestRunnerEarlyExitRace(t *testing.T) {
	s := testFakeSettings(t, "exit 2")
	r := &Runner{}
	if e := r.Start(s, nil); e == nil {
		t.Fatal("early failure reported successful")
	}
}
func TestRestartPreflightKeepsOldProcess(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	r := &Runner{}
	if e := r.Start(s, nil); e != nil {
		t.Fatal(e)
	}
	defer r.Stop()
	_, oldpid, _, _ := r.Running()
	bad := cloneJSON(s)
	bad.Inbounds[0].Port = 54321
	if e := r.Restart(bad, nil); e == nil {
		t.Fatal("expected invalid check")
	}
	running, pid, _, _ := r.Running()
	if !running || pid != oldpid {
		t.Fatalf("previous core lost %v %d %d", running, pid, oldpid)
	}
}
func TestConcurrentSnapshotsDetached(t *testing.T) {
	s := NewStore(t.TempDir())
	s.Settings.Inbounds = []ManagedInbound{{ID: "a", Name: "original"}}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 30; n++ {
				snapshot, _ := s.Snapshot()
				snapshot.Inbounds[0].Name = "changed"
				_ = s.UpdateSettings(func(x *Settings) { x.LogLevel = "info" })
			}
		}()
	}
	wg.Wait()
	snapshot, _ := s.Snapshot()
	if snapshot.Inbounds[0].Name != "original" {
		t.Fatal("snapshot aliases state")
	}
}
func TestFalsePositivePortAndRealProbe(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("SINGBOX_TEST_CORE is not set")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	s := DefaultSettings()
	s.CorePath = core
	s.TestURL = server.URL
	s.TestURL2 = server.URL + "/second"
	result, e := (&Runner{}).Test(s, nil, "direct")
	if e != nil || result["ok"] != true {
		t.Fatalf("probe: %#v %v", result, e)
	}
	t.Logf("real core probe: %#v", result)
	broken := testFakeSettings(t, "exit 1")
	broken.TestURL = server.URL
	broken.TestURL2 = server.URL + "/second"
	result, e = (&Runner{}).Test(broken, nil, "direct")
	if e != nil {
		t.Fatal(e)
	}
	if result["ok"] == true {
		t.Fatalf("failed core reported success: %#v", result)
	}
}
func TestSettingsApplyDoesNotSaveOnPreflightFailure(t *testing.T) {
	s := NewStore(t.TempDir())
	old := testFakeSettings(t, "while :; do sleep 1; done")
	if e := s.UpdateSettings(func(x *Settings) { *x = old }); e != nil {
		t.Fatal(e)
	}
	r := &Runner{}
	if e := r.Start(old, nil); e != nil {
		t.Fatal(e)
	}
	defer r.Stop()
	prior := coreRunner
	coreRunner = r
	defer func() { coreRunner = prior }()
	candidate := cloneJSON(old)
	candidate.Inbounds[0].Port = 54321
	raw, _ := json.Marshal(candidate)
	req := httptest.NewRequest("POST", "/api/settings?apply=1", strings.NewReader(string(raw)))
	w := httptest.NewRecorder()
	(&App{store: s}).updateSettings(w, req)
	if w.Code != 400 {
		t.Fatalf("unexpected %d %s", w.Code, w.Body.String())
	}
	after, _ := s.Snapshot()
	if after.Inbounds[0].Port != 12345 {
		t.Fatal("bad settings persisted")
	}
	if running, _, _, _ := r.Running(); !running {
		t.Fatal("working core stopped")
	}
}
func TestDeletedReferencedProfileRefused(t *testing.T) {
	s := NewStore(t.TempDir())
	p := Profile{Name: "x", Type: "vless"}
	if err := s.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(x *Settings) { x.Inbounds = []ManagedInbound{{ID: "in", Name: "TUN", Target: p.ID}} }); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProfile(p.ID); err == nil {
		t.Fatal("deleted in-use profile")
	}
}

var _ = fmt.Sprint
var _ = time.Second

func TestLinkAndProfileEditsCannotOverwriteEachOther(t *testing.T) {
	s := NewStore(t.TempDir())
	p, err := parseVLESS("vless://00000000-0000-4000-8000-000000000001@example.com:443?security=tls#test")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.UpsertProfile(p); err != nil {
		t.Fatal(err)
	}
	edited := cloneJSON(*p)
	edited.VLESS.Server = "changed.example"
	edited.Link = "vless://00000000-0000-4000-8000-000000000001@other.example:443?security=tls#test"
	data, _ := json.Marshal(edited)
	req := httptest.NewRequest("PUT", "/api/profiles/"+p.ID, strings.NewReader(string(data)))
	w := httptest.NewRecorder()
	(&App{store: s}).upsertProfile(w, req)
	if w.Code != 400 {
		t.Fatalf("silent overwrite: %d %s", w.Code, w.Body.String())
	}
	stored, _ := s.GetProfile(p.ID)
	if stored.VLESS.Server != "example.com" {
		t.Fatal("changed on rejected request")
	}
}
func TestBadUnusedProfileDoesNotBreakWorkingInbound(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "socks", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Target: "direct"}}
	bad := Profile{ID: "bad", Name: "bad", Enabled: true, Type: "vless", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: "id", Security: "unknown"}}
	cfg, err := buildConfig(s, []Profile{bad})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["outbounds"].([]interface{})) != 1 {
		t.Fatal("invalid unused outbound emitted")
	}
	s.Inbounds[0].Target = "bad"
	if _, err = buildConfig(s, []Profile{bad}); err == nil {
		t.Fatal("invalid selected outbound accepted")
	}
}
func TestDuplicateSOCKSListenerRejected(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "one", Type: "socks", Enabled: true, Listen: "0.0.0.0", Port: 1080}, {ID: "two", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080}}
	if _, e := buildConfig(s, nil); e == nil {
		t.Fatal("duplicate listener accepted")
	}
}
func TestCorePathMigrationDoesNotOverrideCustomPaths(t *testing.T) {
	s := DefaultSettings()
	s.CorePath = "/opt/sbin/sing-box-extended"
	migrateBundledCorePath(&s, false)
	if s.CorePath != "/opt/sbin/sing-box-extended" {
		t.Fatal("migrated without binary")
	}
	migrateBundledCorePath(&s, true)
	if s.CorePath != "/opt/libexec/octabox/sing-box-extended" {
		t.Fatal("default did not migrate")
	}
	s.CorePath = "/opt/custom/my-core"
	migrateBundledCorePath(&s, true)
	if s.CorePath != "/opt/custom/my-core" {
		t.Fatal("custom core path changed")
	}
}
