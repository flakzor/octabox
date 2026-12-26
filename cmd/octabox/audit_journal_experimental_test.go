package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestJournalCorruptionFailsClosed(t *testing.T) {
	d := t.TempDir()
	s := NewStore(d)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	orig, _ := s.Snapshot()
	if err := s.replaceBackup(orig, []Profile{{ID: "old"}}); err != nil {
		t.Fatal(err)
	}
	beforeS, _ := os.ReadFile(filepath.Join(d, "settings.json"))
	beforeP, _ := os.ReadFile(filepath.Join(d, "profiles.json"))
	if err := os.WriteFile(filepath.Join(d, pairJournalName), []byte(`{"payload":{"version":1},"sha256":"bad"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(v *Settings) { v.AutoStart = !v.AutoStart }); err == nil {
		t.Fatal("update allowed despite pending journal")
	}
	if err := s.UpsertProfile(&Profile{Type: "vless"}); err == nil {
		t.Fatal("profile write allowed")
	}
	if err := s.DeleteProfile("old"); err == nil {
		t.Fatal("profile deletion allowed")
	}
	a := &App{store: s}
	if err := a.mutateClientRecords(func(_ *[]ClientRecord) (bool, error) { return true, nil }); err == nil {
		t.Fatal("client write allowed")
	}
	if err := NewStore(d).Load(); err == nil {
		t.Fatal("corrupt journal accepted")
	}
	afterS, _ := os.ReadFile(filepath.Join(d, "settings.json"))
	afterP, _ := os.ReadFile(filepath.Join(d, "profiles.json"))
	if !bytes.Equal(beforeS, afterS) || !bytes.Equal(beforeP, afterP) {
		t.Fatal("corruption modified files")
	}
	st, err := os.Stat(filepath.Join(d, pairJournalName))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("journal permissions", st, err)
	}
}
func TestJournalRecoveryFailureIsRetryable(t *testing.T) {
	d := t.TempDir()
	s := NewStore(d)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	old, _ := s.Snapshot()
	old.AutoStart = false
	ps := []Profile{{ID: "old"}}
	if err := s.replaceBackup(old, ps); err != nil {
		t.Fatal(err)
	}
	oldS, err := pairImageRead(filepath.Join(d, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	oldP, err := pairImageRead(filepath.Join(d, "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := savePairJournal(d, pairUndo{Version: 1, Settings: oldS, Profiles: oldP}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "settings.json"), []byte(`{"autoStart":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "profiles.json"), []byte(`[{"id":"new"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(d, "profiles.json.tmp")
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	if err := NewStore(d).Load(); err == nil {
		t.Fatal("failure not reported")
	}
	if _, err := os.Stat(filepath.Join(d, pairJournalName)); err != nil {
		t.Fatal("journal lost", err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	s2 := NewStore(d)
	if err := s2.Load(); err != nil {
		t.Fatal(err)
	}
	got, gotP := s2.Snapshot()
	if !reflect.DeepEqual(got, old) || !reflect.DeepEqual(gotP, ps) {
		t.Fatal("old pair not recovered")
	}
	if _, err := os.Stat(filepath.Join(d, pairJournalName)); !os.IsNotExist(err) {
		t.Fatal("journal remains", err)
	}
}
