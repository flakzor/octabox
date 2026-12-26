package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSecurePermissionsAndSymlink(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.json", "profiles.json", "config.json", "password.hash"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("secret"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := secureConfigPermissions(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.json", "profiles.json", "config.json", "password.hash"} {
		i, e := os.Stat(filepath.Join(dir, name))
		if e != nil || i.Mode().Perm() != 0600 {
			t.Fatalf("%s: %v %v", name, i, e)
		}
	}
	i, _ := os.Stat(dir)
	if i.Mode().Perm() != 0700 {
		t.Fatalf("directory: %o", i.Mode().Perm())
	}
	p := filepath.Join(dir, "profiles.json")
	os.Remove(p)
	outside := filepath.Join(t.TempDir(), "outside")
	os.WriteFile(outside, []byte("x"), 0644)
	os.Symlink(outside, p)
	if err := secureConfigPermissions(dir); err == nil {
		t.Fatal("symlink accepted")
	}
	i, _ = os.Stat(outside)
	if i.Mode().Perm() != 0644 {
		t.Fatal("followed symlink")
	}
}
func TestOrphanCoreIdentityAndPIDReuse(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	path := filepath.Join(t.TempDir(), "core.pid")
	if err := recordCoreIdentity(path, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path + ".identity")
	var id coreIdentity
	if err := json.Unmarshal(b, &id); err != nil {
		t.Fatal(err)
	}
	id.Start = "wrong"
	b, _ = json.Marshal(id)
	os.WriteFile(path+".identity", b, 0600)
	if err := stopRecordedCore(path); err == nil {
		t.Fatal("mismatched process accepted")
	}
	if err := syscall.Kill(cmd.Process.Pid, 0); err != nil {
		t.Fatal("wrong process killed", err)
	}
	if err := recordCoreIdentity(path, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if err := stopRecordedCore(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("pid file retained")
	}
}
func TestOrphanCoreOldLivePIDFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.pid")
	os.WriteFile(path, []byte("1\n"), 0600)
	if err := stopRecordedCore(path); err == nil {
		t.Fatal("unsafe pid accepted")
	}
}

func TestRunnerOrphanAfterPanelCrash(t *testing.T) {
	if os.Getenv("SBX_ORPHAN_CHILD") == "1" {
		dir := os.Getenv("SBX_ORPHAN_DIR")
		s := DefaultSettings()
		s.ConfigDir = dir
		s.CorePath = filepath.Join(dir, "fake-core")
		s.LogFile = filepath.Join(dir, "log")
		s.CorePidFile = filepath.Join(dir, "core.pid")
		s.Inbounds = []ManagedInbound{{ID: "a", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 12345, Target: "direct"}}
		var runner Runner
		if err := runner.Start(s, nil); err != nil {
			os.Exit(3)
		}
		os.WriteFile(filepath.Join(dir, "ready"), []byte("ready"), 0600)
		select {}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "fake-core"), []byte("#!/bin/sh\n[ \"$1\" = check ] && exit 0\n[ \"$1\" = version ] && exit 1\nwhile :; do sleep 1; done\n"), 0755)
	child := exec.Command(os.Args[0], "-test.run=^TestRunnerOrphanAfterPanelCrash$")
	child.Env = append(os.Environ(), "SBX_ORPHAN_CHILD=1", "SBX_ORPHAN_DIR="+dir)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	var id coreIdentity
	defer func() {
		if id.PID > 1 {
			_ = syscall.Kill(id.PID, syscall.SIGKILL)
		}
	}()
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	path := filepath.Join(dir, "core.pid")
	raw, err := os.ReadFile(path + ".identity")
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if err = json.Unmarshal(raw, &id); err != nil {
		t.Fatal(err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	if err := stopRecordedCore(path); err != nil {
		t.Fatal(err)
	}
	if _, err := identifyCore(id.PID); err == nil {
		t.Fatal("orphan survived")
	}
}
