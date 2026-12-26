package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestTunRecoveryJournal(t *testing.T) {
	dir := t.TempDir()
	j, e := tunRecoveryRead(dir)
	if e != nil || j.Version != 1 || len(j.Records) != 0 {
		t.Fatalf("empty %v %v", j, e)
	}
	id, e := identifyCore(os.Getpid())
	if e != nil {
		t.Fatal(e)
	}
	r := tunRecoveryRecord{InboundID: "tun", Name: "tun0", Index: 5, Core: id}
	j.Records = []tunRecoveryRecord{r}
	if e = tunRecoveryWrite(dir, j); e != nil {
		t.Fatal(e)
	}
	got, e := tunRecoveryRead(dir)
	if e != nil || len(got.Records) != 1 || got.Records[0] != r {
		t.Fatalf("roundtrip %v %v", got, e)
	}
	st, e := os.Stat(filepath.Join(dir, "tun-recovery-journal.json"))
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("mode %v %v", st, e)
	}
	j.Records = append(j.Records, r)
	if e = tunRecoveryWrite(dir, j); e == nil {
		t.Fatal("duplicate accepted")
	}
	if e = tunRecoveryOwner(os.Getpid(), "not-a-tun"); e == nil {
		t.Fatal("invalid owner accepted")
	}
}

func TestTunRecoveryOwnerNetns(t *testing.T) {
	if os.Getenv("SBX_TUN_RECOVERY_NETNS") != "1" {
		t.Skip("needs disposable root network namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil || self == os.Getenv("SBX_TUN_HOST_NETNS") || os.Getenv("SBX_TUN_HOST_NETNS") == "" || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	fd, e := syscall.Open("/dev/net/tun", syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer syscall.Close(fd)
	var req [40]byte
	copy(req[:16], "sbxrec0")
	binary.NativeEndian.PutUint16(req[16:18], 0x1001)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(0x400454ca), uintptr(unsafe.Pointer(&req[0])))
	if errno != 0 {
		t.Fatal(errno)
	}
	iface, e := net.InterfaceByName("sbxrec0")
	if e != nil {
		t.Fatal(e)
	}
	id, e := identifyCore(os.Getpid())
	if e != nil {
		t.Fatal(e)
	}
	r := tunRecoveryRecord{InboundID: "tun", Name: iface.Name, Index: iface.Index, Core: id}
	if e = tunRecoveryCheckIdentity(r); e != nil {
		t.Fatal(e)
	}
	wrong := r
	wrong.Index++
	if e = tunRecoveryCheckIdentity(wrong); e == nil {
		t.Fatal("accepted wrong index")
	}
	wrong = r
	wrong.Core.Start = "0"
	if e = tunRecoveryCheckIdentity(wrong); e == nil {
		t.Fatal("accepted wrong process generation")
	}
	if e = syscall.Close(fd); e != nil {
		t.Fatal(e)
	}
	if e = tunRecoveryCheckIdentity(r); e == nil {
		t.Fatal("accepted closed TUN")
	}
}

func TestTunRecoveryTransitionsE2E(t *testing.T) {
	core := os.Getenv("SBX_GUARD_TEST_CORE")
	if core == "" || os.Getenv("SBX_GUARD_NETNS_TEST") != "1" {
		t.Skip("requires core and disposable namespace")
	}
	self, e := os.Readlink("/proc/self/ns/net")
	if e != nil {
		t.Fatal(e)
	}
	host, e := os.Readlink("/proc/1/ns/net")
	if e != nil || self == host || os.Geteuid() != 0 {
		t.Fatal("refusing host network")
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "core.json")
	raw := `{"log":{"level":"warn"},"inbounds":[{"type":"tun","tag":"in","interface_name":"sbxrec0","address":["172.31.250.1/30"],"auto_route":false,"stack":"system"}],"outbounds":[{"type":"direct"}]}`
	if e = os.WriteFile(config, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	var cmd *exec.Cmd
	start := func() {
		t.Helper()
		cmd = exec.Command(core, "run", "-c", config)
		cmd.Stderr = os.Stderr
		if e = cmd.Start(); e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 100; i++ {
			if _, e = net.InterfaceByName("sbxrec0"); e == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("TUN did not appear")
	}
	stop := func() {
		if cmd != nil {
			cmd.Process.Kill()
			cmd.Wait()
			cmd = nil
		}
	}
	defer stop()
	start()
	old := coreRunner
	defer func() { coreRunner = old }()
	p := Profile{ID: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 12345, UUID: "00000000-0000-4000-8000-000000000001"}}
	in := ManagedInbound{ID: "in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "out", InterfaceName: "sbxrec0", Address: "172.31.250.1/30"}
	settings := DefaultSettings()
	settings.Inbounds = []ManagedInbound{in}
	settings.TestURL = "http://example.org/"
	st := NewStore(dir)
	st.Settings = settings
	st.Profiles = []Profile{p}
	coreRunner = &Runner{cmd: cmd, startedAt: time.Now(), activeSettings: cloneJSON(settings), activeProfiles: []Profile{p}}
	app := &App{store: st}
	m := newTunMonitor(app)
	ok := false
	probe := func(context.Context, Settings, []Profile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": ok, "httpCode": 0}, nil
	}
	m.probe = probe
	up := func() bool {
		t.Helper()
		iface, e := net.InterfaceByName("sbxrec0")
		if e != nil {
			t.Fatal(e)
		}
		return iface.Flags&net.FlagUp != 0
	}
	journalPath := filepath.Join(dir, "tun-recovery-journal.json")
	// Unreadable journal represented as a directory: a failed journal read
	// must never be followed by a link-down transition.
	if err := os.Mkdir(journalPath, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		m.check(context.Background(), "in")
	}
	if !up() {
		t.Fatal("disabled TUN despite failed journal write")
	}
	if err := os.Remove(journalPath); err != nil {
		t.Fatal(err)
	}
	// /proc allows missing-file lookup but rejects creating a journal, even
	// when this test runs as root. This exercises the actual write failure.
	st.dir = "/proc"
	m = newTunMonitor(app)
	m.probe = probe
	for i := 0; i < 4; i++ {
		m.check(context.Background(), "in")
	}
	if !up() {
		t.Fatal("disabled TUN after failed journal write")
	}
	st.dir = dir
	m = newTunMonitor(app)
	m.probe = probe
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("did not disable")
	}
	j, e := tunRecoveryRead(dir)
	if e != nil || len(j.Records) != 1 {
		t.Fatalf("no journal %#v %v", j, e)
	}
	// Corruption must not cause an unsafe restore or discard the evidence.
	original, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(journalPath, []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	broken := newTunMonitor(app)
	broken.probe = probe
	ok = true
	broken.cycle(context.Background())
	broken.cycle(context.Background())
	if up() {
		t.Fatal("corrupt journal restored TUN")
	}
	if err = os.WriteFile(journalPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	// A new monitor has no memory but the Runner still identifies the same core.
	m = newTunMonitor(app)
	m.probe = probe
	ok = true
	m.check(context.Background(), "in")
	if up() {
		t.Fatal("early recovery")
	}
	m.check(context.Background(), "in")
	if !up() {
		t.Fatal("journal did not restore")
	}
	ok = false
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("second down failed")
	}
	st.Settings.Inbounds[0].MonitorOutbound = false
	// Neither reconciliation nor the in-memory fallback may restore a TUN
	// if the recorded owner can no longer be verified.
	m.tunOwner = func(int, string) error { return errors.New("simulated ownership mismatch") }
	m.cycle(context.Background())
	if up() {
		t.Fatal("restored without verified TUN owner")
	}
	m.tunOwner = tunRecoveryOwner
	m.cycle(context.Background())
	if !up() {
		t.Fatal("disabled control did not restore")
	}
	st.Settings.Inbounds[0].MonitorOutbound = true
	coreRunner.activeSettings = cloneJSON(st.Settings)
	m = newTunMonitor(app)
	m.probe = probe
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("third down failed")
	}
	oldPID := cmd.Process.Pid
	stop()
	start()
	if cmd.Process.Pid == oldPID {
		t.Fatal("core PID reused in test")
	}
	coreRunner.cmd = cmd
	coreRunner.startedAt = time.Now()
	m = newTunMonitor(app)
	m.cycle(context.Background())
	if up() {
		t.Fatal("failover intent not transferred to new core")
	}
	j, e = tunRecoveryRead(dir)
	if e != nil || len(j.Records) != 1 || j.Records[0].Core.PID != cmd.Process.Pid || j.Records[0].Pending {
		t.Fatalf("transferred journal %#v %v", j, e)
	}
	// Crash window after recording a transfer but before link-down.
	j.Records[0].Pending = true
	if e = tunRecoveryWrite(dir, j); e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("ip", "link", "set", "dev", "sbxrec0", "up").CombinedOutput(); e != nil {
		t.Fatalf("up %v %s", e, out)
	}
	m.change = func(string, int, bool) error { return errors.New("injected link failure") }
	m.cycle(context.Background())
	if !up() {
		t.Fatal("failed link operation unexpectedly changed link")
	}
	m.change = tunGuardLinkChange
	m.cycle(context.Background())
	if up() {
		t.Fatal("pending transfer did not retry DOWN")
	}
	j, e = tunRecoveryRead(dir)
	if e != nil || len(j.Records) != 1 || j.Records[0].Pending {
		t.Fatalf("pending transfer not finalized: %#v %v", j, e)
	}
	// A changed profile must not carry a DOWN intent to a replacement core.
	st.Settings.Inbounds[0].MonitorOutbound = false
	m.cycle(context.Background())
	if !up() {
		t.Fatal("control disable did not restore")
	}
	st.Settings.Inbounds[0].MonitorOutbound = true
	coreRunner.activeSettings = cloneJSON(st.Settings)
	m = newTunMonitor(app)
	m.probe = probe
	for i := 0; i < 3; i++ {
		m.check(context.Background(), "in")
	}
	if up() {
		t.Fatal("final DOWN failed")
	}
	stop()
	st.Profiles[0].VLESS.Port++
	start()
	coreRunner.cmd = cmd
	coreRunner.startedAt = time.Now()
	coreRunner.activeProfiles = cloneJSON(st.Profiles)
	m = newTunMonitor(app)
	m.probe = probe
	m.cycle(context.Background())
	if !up() {
		t.Fatal("transferred intent across changed profile")
	}
	j, e = tunRecoveryRead(dir)
	if e != nil || len(j.Records) != 0 {
		t.Fatalf("stale config record remained: %#v %v", j, e)
	}
}
