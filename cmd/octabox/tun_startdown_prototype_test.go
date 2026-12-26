package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrototypeStartupEligibility(t *testing.T) {
	dir := t.TempDir()
	s := DefaultSettings()
	p := Profile{ID: "out", Type: "vless", Enabled: true, VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 12345, UUID: "00000000-0000-4000-8000-000000000001"}}
	in := ManagedInbound{ID: "in", Type: "tun", Enabled: true, MonitorOutbound: true, Target: "out", InterfaceName: "sbxnone0", Address: "172.31.250.1/30"}
	s.Inbounds = []ManagedInbound{in}
	profiles := []Profile{p}
	child := exec.Command("sleep", "60")
	if e := child.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { child.Process.Kill(); child.Wait() }()
	identity, e := identifyCore(child.Process.Pid)
	if e != nil {
		t.Fatal(e)
	}
	sig, e := tunRecoverySignature(in, s, profiles)
	if e != nil {
		t.Fatal(e)
	}
	record := tunRecoveryRecord{InboundID: in.ID, Name: in.InterfaceName, Index: 4, Core: identity, Signature: sig}
	j := tunRecoveryJournal{Version: 1, Records: []tunRecoveryRecord{record}}
	if e = tunRecoveryWrite(dir, j); e != nil {
		t.Fatal(e)
	}
	if _, e = tunStartupDownCandidates(dir, s, profiles); e == nil || !strings.Contains(e.Error(), "still running") {
		t.Fatalf("live old core accepted: %v", e)
	}
	child.Process.Kill()
	child.Wait()
	got, e := tunStartupDownCandidates(dir, s, profiles)
	if e != nil || len(got) != 1 || got[0].Name != in.InterfaceName {
		t.Fatalf("stale record not accepted: %#v %v", got, e)
	}
	changed := s
	changed.TestURL = "http://different/"
	got, e = tunStartupDownCandidates(dir, changed, profiles)
	if e != nil || len(got) != 0 {
		t.Fatalf("changed configuration accepted: %#v %v", got, e)
	}
	in.InterfaceName = "lo"
	s.Inbounds = []ManagedInbound{in}
	sig, e = tunRecoverySignature(in, s, profiles)
	if e != nil {
		t.Fatal(e)
	}
	record.Name = "lo"
	record.Signature = sig
	j.Records[0] = record
	if e = tunRecoveryWrite(dir, j); e != nil {
		t.Fatal(e)
	}
	if _, e = tunStartupDownCandidates(dir, s, profiles); e == nil || !strings.Contains(e.Error(), "already exists") {
		t.Fatalf("pre-existing device accepted: %v", e)
	}
	if e = os.WriteFile(filepath.Join(dir, "tun-recovery-journal.json"), []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = tunStartupDownCandidates(dir, s, profiles); e == nil {
		t.Fatal("corrupt journal accepted")
	}
}
func TestPrototypeCoreCapability(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad")
	good := filepath.Join(dir, "good")
	if e := os.WriteFile(bad, []byte("#!/bin/sh\necho ordinary\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(good, []byte("#!/bin/sh\necho SBX-TUN-START-DOWN-EXCL-V1\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := tunStartupDownCapability(bad); e == nil {
		t.Fatal("unmodified core accepted")
	}
	if e := tunStartupDownCapability(good); e != nil {
		t.Fatal(e)
	}
}
