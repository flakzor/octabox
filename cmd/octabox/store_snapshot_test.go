package main

import "testing"

func TestStorePartialSnapshotsAreDetached(t *testing.T) {
	store := NewStore(t.TempDir())
	store.Settings.Inbounds = []ManagedInbound{{ID: "a", Name: "original"}}
	store.Profiles = []Profile{{ID: "p1", Name: "prof"}}
	s := store.settingsSnapshot()
	s.Inbounds[0].Name = "mutated"
	if store.Settings.Inbounds[0].Name != "original" {
		t.Fatal("settings snapshot shares state with store")
	}
	ps := store.profilesSnapshot()
	ps[0].Name = "mutated"
	if store.Profiles[0].Name != "prof" {
		t.Fatal("profiles snapshot shares state with store")
	}
}
