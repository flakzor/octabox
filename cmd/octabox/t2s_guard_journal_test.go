package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestT2SJournalRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	empty, err := t2sJournalRead(dir)
	if err != nil || empty.Version != 1 || len(empty.Records) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}
	rec := t2sGuardRecord{InboundID: "socks-1", Name: "t2s0", Index: 35, BootID: "boot-id"}
	j := t2sGuardJournal{Version: 1, Records: []t2sGuardRecord{rec}}
	if err = t2sJournalWrite(dir, j); err != nil {
		t.Fatal(err)
	}
	got, err := t2sJournalRead(dir)
	if err != nil || len(got.Records) != 1 || got.Records[0] != rec {
		t.Fatalf("roundtrip %#v %v", got, err)
	}
	st, err := os.Stat(filepath.Join(dir, "t2s-guard-journal.json"))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("permissions %v %v", st, err)
	}
	for _, bad := range []t2sGuardJournal{{Version: 2}, {Version: 1, Records: []t2sGuardRecord{rec, rec}}, {Version: 1, Records: []t2sGuardRecord{{InboundID: "x", Name: "eth0", Index: 1, BootID: "x"}}}} {
		if err = t2sJournalWrite(dir, bad); err == nil {
			t.Fatalf("accepted %#v", bad)
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "t2s-guard-journal.json"), []byte(`{"version":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = t2sJournalRead(dir); err == nil {
		t.Fatal("accepted unsupported journal")
	}
}
