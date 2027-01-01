package main

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// useTempHookDir points the netfilter.d hook directory at a temp dir so tests
// never touch /opt.
func useTempHookDir(t *testing.T) {
	t.Helper()
	old := clientNATHookDir
	clientNATHookDir = t.TempDir()
	t.Cleanup(func() { clientNATHookDir = old })
}

func TestClientNATHookRender(t *testing.T) {
	s := renderClientNATHook("OCTACN_1_2", []string{"tun0", "nwg2"})
	for _, want := range []string{
		"#!/bin/sh",
		"[ \"${type:-$1}\" = \"iptables\" ] || exit 0",
		"[ \"${table:-$2}\" = \"nat\" ] || exit 0",
		"chain=OCTACN_1_2",
		"iptables -t nat -F \"$chain\" 2>/dev/null",
		"iptables -t nat -N \"$chain\" 2>/dev/null",
		"iptables -t nat -A \"$chain\" -o tun0 -p tcp -j ACCEPT",
		"iptables -t nat -A \"$chain\" -o tun0 -p udp -j ACCEPT",
		"iptables -t nat -A \"$chain\" -o nwg2 -p tcp -j ACCEPT",
		"iptables -t nat -A \"$chain\" -o nwg2 -p udp -j ACCEPT",
		"iptables -t nat -C POSTROUTING -j \"$chain\" 2>/dev/null || iptables -t nat -I POSTROUTING 1 -j \"$chain\" 2>/dev/null",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("в хуке нет %q:\n%s", want, s)
		}
	}
}

func TestClientNATHookInstallRemove(t *testing.T) {
	useTempHookDir(t)
	if err := installClientNATHook("OCTACN_1_2", []string{"tun0"}); err != nil {
		t.Fatal(err)
	}
	p := clientNATHookPath()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0755 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
	b, _ := os.ReadFile(p)
	if string(b) != renderClientNATHook("OCTACN_1_2", []string{"tun0"}) {
		t.Fatal("content mismatch")
	}
	before := st.ModTime()
	if err := installClientNATHook("OCTACN_1_2", []string{"tun0"}); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(p)
	if !st2.ModTime().Equal(before) {
		t.Fatal("hook rewritten without changes")
	}
	if err := installClientNATHook("bad chain", nil); err == nil {
		t.Fatal("invalid chain accepted")
	}
	if err := removeClientNATHook(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("hook still present")
	}
	if err := removeClientNATHook(); err != nil {
		t.Fatal("second remove:", err)
	}
}

func TestClientNATHookRuns(t *testing.T) {
	installFakeNAT(t)
	useTempHookDir(t)
	if err := installClientNATHook("OCTACN_7_9", []string{"tun0"}); err != nil {
		t.Fatal(err)
	}
	run := func(env ...string) {
		t.Helper()
		cmd := exec.Command("/bin/sh", clientNATHookPath())
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("hook failed: %v %s", err, out)
		}
	}
	run("type=iptables", "table=filter")
	if natRun("-L", "OCTACN_7_9", "-n") == nil {
		t.Fatal("hook ran for wrong table")
	}
	run("type=ip6tables", "table=nat")
	if natRun("-L", "OCTACN_7_9", "-n") == nil {
		t.Fatal("hook ran for wrong family")
	}
	run("type=iptables", "table=nat")
	inner := fakeRules(t, "OCTACN_7_9")
	if !natRuleIn(clientNATRuleSpec("tun0", "tcp"), inner) || !natRuleIn(clientNATRuleSpec("tun0", "udp"), inner) {
		t.Fatal("rules missing:", inner)
	}
	post := fakeRules(t, "POSTROUTING")
	if len(post) == 0 || !reflect.DeepEqual(post[0], []string{"-j", "OCTACN_7_9"}) {
		t.Fatal("jump missing:", post)
	}
	// A second run must not duplicate rules or the jump.
	run("type=iptables", "table=nat")
	if len(fakeRules(t, "OCTACN_7_9")) != 2 {
		t.Fatal("rules duplicated:", fakeRules(t, "OCTACN_7_9"))
	}
	post = fakeRules(t, "POSTROUTING")
	if len(post) != 1 {
		t.Fatal("jump duplicated:", post)
	}
}

func TestClientNATInterfaces(t *testing.T) {
	old := distribution
	defer func() { distribution = old }()
	distribution = "keenetic"
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{Type: "tun", Enabled: true, InterfaceName: "tun0"}, {Type: "tun", Enabled: true, InterfaceName: "tun0"}, {Type: "tun", Enabled: true, InterfaceName: "tun1"}, {Type: "tun", Enabled: false, InterfaceName: "tun2"}, {Type: "socks", Enabled: true, InterfaceName: "eth0"}, {Type: "tun", Enabled: true, InterfaceName: "bad/name"}}
	if got := clientNATInterfaces(s); !reflect.DeepEqual(got, []string{"tun0", "tun1"}) {
		t.Fatal(got)
	}
	distribution = "ubuntu"
	if len(clientNATInterfaces(s)) != 0 {
		t.Fatal("ubuntu must not alter NAT")
	}
}
func TestClientNATChainNames(t *testing.T) {
	for _, v := range []string{"OCTACN_123_456", "OCTACN_1_2"} {
		if !validClientNATChain.MatchString(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"OCTACN_x_1", "OCTACN_1_2 -j DROP", "OTHER_1_2"} {
		if validClientNATChain.MatchString(v) {
			t.Fatal(v)
		}
	}
}

// installFakeNAT installs a small but faithful iptables model: ordered rule
// lists for POSTROUTING and user chains, positional and spec deletion, and the
// full `-S` output shape the real tool prints.
func installFakeNAT(t *testing.T) (statePath, logFile string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "iptables")
	state := filepath.Join(dir, "state")
	logFile = filepath.Join(dir, "calls")
	script := `#!/usr/bin/python3
import sys,os,json,fcntl
p=os.environ['FAKE_NAT_STATE']; f=open(p,'a+'); fcntl.flock(f,fcntl.LOCK_EX); f.seek(0)
try: s=json.load(f)
except: s={'user':{},'POSTROUTING':[]}
a=sys.argv[1:]; open(os.environ['FAKE_NAT_LOG'],'a').write(' '.join(a)+'\n')
if a[:2]!=['-t','nat']: sys.exit(2)
a=a[2:]; op=a[0]; x=a[1:]; ok=True
def rules(c):
    return s['POSTROUTING'] if c=='POSTROUTING' else s['user'].get(c)
def exists(c):
    return c=='POSTROUTING' or c in s['user']
if op=='-S':
    if x:
        ok=exists(x[0])
        if ok:
            if x[0] in s['user']: print('-N '+x[0])
            for r in rules(x[0]): print('-A '+x[0]+' '+' '.join(r))
    else:
        for c in s['user']:
            print('-N '+c)
            for r in s['user'][c]: print('-A '+c+' '+' '.join(r))
        for r in s['POSTROUTING']: print('-A POSTROUTING '+' '.join(r))
elif op=='-N':
    ok=x[0]!='POSTROUTING' and x[0] not in s['user']
    if ok: s['user'][x[0]]=[]
elif op=='-L': ok=exists(x[0])
elif op=='-A':
    ok=exists(x[0])
    if ok: rules(x[0]).append(x[1:])
elif op=='-I':
    ok=exists(x[0])
    if ok:
        pos=int(x[1])-1 if len(x)>2 and x[1].isdigit() else 0
        rule=x[2:] if len(x)>2 and x[1].isdigit() else x[1:]
        rules(x[0]).insert(pos,rule)
elif op=='-C':
    ok=exists(x[0]) and x[1:] in rules(x[0])
elif op=='-D':
    ok=exists(x[0])
    if ok:
        try:
            idx=int(x[1])-1 if x[1].isdigit() else rules(x[0]).index(x[1:])
            ok=0<=idx<len(rules(x[0]))
            if ok: del rules(x[0])[idx]
        except ValueError: ok=False
elif op=='-F':
    ok=exists(x[0])
    if ok: rules(x[0])[:]=[]
elif op=='-X':
    referenced=any(len(r)>=2 and r[-2]=='-j' and r[-1]==x[0] for r in s['POSTROUTING']+sum(s['user'].values(),[]))
    ok=x[0] in s['user'] and not s['user'][x[0]] and not referenced
    if ok: del s['user'][x[0]]
else: ok=False
f.seek(0);f.truncate();json.dump(s,f);f.flush();fcntl.flock(f,fcntl.LOCK_UN);f.close();sys.exit(0 if ok else 1)
`
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_NAT_STATE", state)
	t.Setenv("FAKE_NAT_LOG", logFile)
	return state, logFile
}

type natStatusLog struct {
	mu  sync.Mutex
	all []string
}

func (l *natStatusLog) add(v string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, v)
}
func (l *natStatusLog) last() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.all) == 0 {
		return ""
	}
	return l.all[len(l.all)-1]
}
func (l *natStatusLog) seen(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, v := range l.all {
		if strings.Contains(v, substr) {
			return true
		}
	}
	return false
}

func fakeRules(t *testing.T, chain string) [][]string {
	t.Helper()
	out, err := natCapture("-S", chain)
	if err != nil {
		t.Fatalf("chain %s missing: %v", chain, err)
	}
	chains, post := parseNATSnapshot(out)
	if chain == "POSTROUTING" {
		return post
	}
	return chains[chain]
}

// damageDeleteChain removes a chain the way the unknown device actor did:
// fully, while the monitor keeps repairing. Retries absorb that race.
func damageDeleteChain(t *testing.T, chain string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		for natRun("-D", "POSTROUTING", "-j", chain) == nil {
		}
		_ = natRun("-F", chain)
		if natRun("-X", chain) == nil && natRun("-L", chain, "-n") != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("could not delete chain %s", chain)
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

// fastClientNATTicks shrinks the monitor's safety-net interval so restore
// waits in these tests stay in the millisecond range; production uses the
// 10s default (the netfilter.d hook covers NDMS rewrites instantly).
func fastClientNATTicks(t *testing.T) {
	t.Helper()
	old := clientNATInterval
	clientNATInterval = 100 * time.Millisecond
	t.Cleanup(func() { clientNATInterval = old })
}

func TestClientNATLifecycle(t *testing.T) {
	fastClientNATTicks(t)
	_, logFile := installFakeNAT(t)
	useTempHookDir(t)
	old := distribution
	defer func() { distribution = old }()
	distribution = "keenetic"
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{Type: "tun", Enabled: true, InterfaceName: "tun0"}}
	core := exec.Command("sleep", "30")
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = core.Process.Kill(); _, _ = core.Process.Wait() }()
	status := &natStatusLog{}
	lease, err := startClientNAT(s, core.Process.Pid, status.add)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(logFile)
	calls := string(b)
	for _, v := range []string{"-A " + lease.chain + " -o tun0 -p tcp -j ACCEPT", "-A " + lease.chain + " -o tun0 -p udp -j ACCEPT", "-I POSTROUTING 1 -j " + lease.chain} {
		if !strings.Contains(calls, v) {
			t.Fatalf("missing %s in %s", v, calls)
		}
	}
	lease.close()
	if err := natRun("-L", lease.chain, "-n"); err == nil {
		t.Fatal("chain remained after stop")
	}
	lease2, err := startClientNAT(s, core.Process.Pid, status.add)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = core.Process.Wait()
	waitFor(t, 8*time.Second, "watchdog removal after core exit", func() bool {
		return natRun("-L", lease2.chain, "-n") != nil
	})
	lease2.close()
	stale := "OCTACN_12345_67890"
	if err := natRun("-N", stale); err != nil {
		t.Fatal(err)
	}
	if err := natRun("-I", "POSTROUTING", "1", "-j", stale); err != nil {
		t.Fatal(err)
	}
	if err := clearStaleClientNAT(); err != nil {
		t.Fatal(err)
	}
	if err := natRun("-L", stale, "-n"); err == nil {
		t.Fatal("stale chain remained")
	}

	// Exercise the watchdog independently with a simulated panel dying while a core lives.
	panel := exec.Command("sleep", "30")
	liveCore := exec.Command("sleep", "30")
	if err := panel.Start(); err != nil {
		t.Fatal(err)
	}
	if err := liveCore.Start(); err != nil {
		_ = panel.Process.Kill()
		t.Fatal(err)
	}
	defer func() {
		_ = panel.Process.Kill()
		_, _ = panel.Process.Wait()
		_ = liveCore.Process.Kill()
		_, _ = liveCore.Process.Wait()
	}()
	panelID, err := identifyCore(panel.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	coreID, err := identifyCore(liveCore.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	crashChain := "OCTACN_321_654"
	if err := natRun("-N", crashChain); err != nil {
		t.Fatal(err)
	}
	if err := natRun("-I", "POSTROUTING", "1", "-j", crashChain); err != nil {
		t.Fatal(err)
	}
	watchdog := exec.Command("/bin/sh", "-c", clientNATWatcher, "test", crashChain,
		strconv.Itoa(panel.Process.Pid), panelID.Start, strconv.Itoa(liveCore.Process.Pid), coreID.Start)
	if err := watchdog.Start(); err != nil {
		t.Fatal(err)
	}
	if err := panel.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = panel.Process.Wait()
	done := make(chan error, 1)
	go func() { done <- watchdog.Wait() }()
	select {
	case <-done:
	case <-time.After(7 * time.Second):
		_ = watchdog.Process.Kill()
		t.Fatal("watchdog did not stop")
	}
	if err := natRun("-L", crashChain, "-n"); err == nil {
		t.Fatal("chain remained after panel crash")
	}
}

// TestClientNATWatcherIdentity proves the watchdog distinguishes a recycled
// PID: a wrong start time means the process is not the one we own.
func TestClientNATWatcherIdentity(t *testing.T) {
	installFakeNAT(t)
	core := exec.Command("sleep", "30")
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = core.Process.Kill(); _, _ = core.Process.Wait() }()
	chain := "OCTACN_111_222"
	if err := natRun("-N", chain); err != nil {
		t.Fatal(err)
	}
	if err := natRun("-I", "POSTROUTING", "1", "-j", chain); err != nil {
		t.Fatal(err)
	}
	watchdog := exec.Command("/bin/sh", "-c", clientNATWatcher, "test", chain,
		strconv.Itoa(core.Process.Pid), "1", strconv.Itoa(core.Process.Pid), "2")
	if err := watchdog.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- watchdog.Wait() }()
	select {
	case <-done:
	case <-time.After(7 * time.Second):
		_ = watchdog.Process.Kill()
		t.Fatal("watchdog kept running with wrong identities")
	}
	if err := natRun("-L", chain, "-n"); err == nil {
		t.Fatal("chain remained after identity mismatch")
	}
}

// TestClientNATReconcileRestores reproduces the device failure: the whole
// chain disappears while the core keeps running, and the monitor repairs it
// without touching conntrack or restarting anything.
func TestClientNATReconcileRestores(t *testing.T) {
	fastClientNATTicks(t)
	installFakeNAT(t)
	useTempHookDir(t)
	var logBuf bytes.Buffer
	log.SetOutput(&logBuf)
	defer log.SetOutput(os.Stderr)
	old := distribution
	defer func() { distribution = old }()
	distribution = "keenetic"
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{Type: "tun", Enabled: true, InterfaceName: "tun0"}}
	core := exec.Command("sleep", "30")
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = core.Process.Kill(); _, _ = core.Process.Wait() }()
	status := &natStatusLog{}
	lease, err := startClientNAT(s, core.Process.Pid, status.add)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.close()
	// A live router always has foreign rules in nat; the pre-repair snapshot
	// must show them. Seed one before the damage.
	if err := natRun("-A", "POSTROUTING", "-s", "203.0.113.9", "-j", "ACCEPT"); err != nil {
		t.Fatal(err)
	}
	damageDeleteChain(t, lease.chain)
	waitFor(t, 5*time.Second, "chain restore", func() bool {
		return natRun("-L", lease.chain, "-n") == nil
	})
	waitFor(t, 2*time.Second, "jump restore", func() bool {
		post := fakeRules(t, "POSTROUTING")
		return len(post) > 0 && reflect.DeepEqual(post[0], []string{"-j", lease.chain})
	})
	inner := fakeRules(t, lease.chain)
	if !natRuleIn(clientNATRuleSpec("tun0", "tcp"), inner) || !natRuleIn(clientNATRuleSpec("tun0", "udp"), inner) {
		t.Fatal("rules not restored:", inner)
	}
	waitFor(t, 2*time.Second, "restore status", func() bool { return status.seen("восстановлена") })
	// Verify-after-write may briefly report a concurrent change; the settled
	// status must come back to active.
	waitFor(t, 3*time.Second, "stable active status", func() bool {
		return strings.Contains(status.last(), "активна")
	})
	// Forensics: the first repair of a window logs the pre-repair nat table for
	// the operator; later repairs in the same storm stay one-liners.
	if !strings.Contains(logBuf.String(), "таблица nat до ремонта") || !strings.Contains(logBuf.String(), "восстановление") {
		t.Fatal("нет снимка таблицы в журнале ремонта:", logBuf.String())
	}

	// The jump alone disappearing must also be repaired.
	if err := natRun("-D", "POSTROUTING", "-j", lease.chain); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "jump-only restore", func() bool {
		post := fakeRules(t, "POSTROUTING")
		return len(post) > 0 && reflect.DeepEqual(post[0], []string{"-j", lease.chain})
	})

	// A jump pushed off the first position is moved back before general rules.
	if err := natRun("-I", "POSTROUTING", "1", "-s", "203.0.113.9", "-j", "ACCEPT"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "jump priority repair", func() bool {
		post := fakeRules(t, "POSTROUTING")
		return len(post) > 1 && reflect.DeepEqual(post[0], []string{"-j", lease.chain}) &&
			reflect.DeepEqual(post[1], []string{"-s", "203.0.113.9", "-j", "ACCEPT"})
	})
	// All repairs above happen within one window: exactly one table snapshot.
	if n := strings.Count(logBuf.String(), "таблица nat до ремонта"); n != 1 {
		t.Fatalf("ожидался один снимок таблицы за окно, получено %d:\n%s", n, logBuf.String())
	}
}

// TestClientNATReconcileRefusesForeign: a chain holding rules this application
// did not install is left untouched, even when its own rules are damaged.
func TestClientNATReconcileRefusesForeign(t *testing.T) {
	fastClientNATTicks(t)
	installFakeNAT(t)
	useTempHookDir(t)
	old := distribution
	defer func() { distribution = old }()
	distribution = "keenetic"
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{Type: "tun", Enabled: true, InterfaceName: "tun0"}}
	core := exec.Command("sleep", "30")
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = core.Process.Kill(); _, _ = core.Process.Wait() }()
	status := &natStatusLog{}
	lease, err := startClientNAT(s, core.Process.Pid, status.add)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.close()
	foreign := []string{"-s", "203.0.113.9", "-j", "ACCEPT"}
	if err := natRun(append([]string{"-A", lease.chain}, foreign...)...); err != nil {
		t.Fatal(err)
	}
	if err := natRun(append([]string{"-D", lease.chain}, clientNATRuleSpec("tun0", "tcp")...)...); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "refusal status", func() bool { return status.seen("лишние или повторные") })
	time.Sleep(1500 * time.Millisecond) // one more monitor tick must not repair
	inner := fakeRules(t, lease.chain)
	if natRuleIn(clientNATRuleSpec("tun0", "tcp"), inner) {
		t.Fatal("repaired despite foreign rule:", inner)
	}
	if !natRuleIn(foreign, inner) {
		t.Fatal("foreign rule lost:", inner)
	}
	// Removing the foreign rule unblocks a normal repair.
	if err := natRun(append([]string{"-D", lease.chain}, foreign...)...); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "repair after foreign removal", func() bool {
		return natRuleIn(clientNATRuleSpec("tun0", "tcp"), fakeRules(t, lease.chain))
	})
}
