package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAuditPreStartRecoveryCrossProcessLock(t *testing.T) {
	if d := os.Getenv("SBX_LOCK_TEST_DIR"); d != "" {
		err := stopRecordedOrphan(d)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Fatalf("busy lock expected: %v", err)
		}
		return
	}
	d := t.TempDir()
	s := NewStore(d)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	old, _ := s.Snapshot()
	old.CorePidFile = filepath.Join(d, "no-core.pid")
	old.AutoStart = false
	if err := s.replaceBackup(old, []Profile{{ID: "old"}}); err != nil {
		t.Fatal(err)
	}
	a, err := pairImageRead(filepath.Join(d, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := pairImageRead(filepath.Join(d, "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := savePairJournal(d, pairUndo{Version: 1, Settings: a, Profiles: b}); err != nil {
		t.Fatal(err)
	}
	damaged := []byte(`{"autoStart":`)
	if err := os.WriteFile(filepath.Join(d, "settings.json"), damaged, 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := lockPairTransaction(d)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAuditPreStartRecoveryCrossProcessLock$")
	cmd.Env = append(os.Environ(), "SBX_LOCK_TEST_DIR="+d)
	out, err := cmd.CombinedOutput()
	if err != nil {
		lock.Close()
		t.Fatalf("child: %v %s", err, out)
	}
	now, err := os.ReadFile(filepath.Join(d, "settings.json"))
	if err != nil || !bytes.Equal(now, damaged) {
		lock.Close()
		t.Fatal("child modified active transaction", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := stopRecordedOrphan(d); err != nil {
		t.Fatal("recovery before orphan check failed", err)
	}
	now, err = os.ReadFile(filepath.Join(d, "settings.json"))
	if err != nil || !bytes.Equal(now, a.Data) {
		t.Fatal("old settings not recovered", err)
	}
	if _, err := os.Lstat(filepath.Join(d, pairJournalName)); !os.IsNotExist(err) {
		t.Fatal("journal remains", err)
	}
}
func TestAuditPairLockRejectsSymlink(t *testing.T) {
	d := t.TempDir()
	victim := filepath.Join(d, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(d, pairLockName)); err != nil {
		t.Fatal(err)
	}
	if f, err := lockPairTransaction(d); err == nil {
		f.Close()
		t.Fatal("accepted symlink lock")
	}
	data, _ := os.ReadFile(victim)
	if string(data) != "keep" {
		t.Fatal("victim changed")
	}
}
