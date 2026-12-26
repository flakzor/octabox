package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClient170IdentityAndPersistence(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s, clients: &clientManager{}}
	mk := func(typ, ip string) coreConnection {
		var c coreConnection
		c.Metadata.Type = typ
		c.Metadata.SourceIP = ip
		return c
	}
	snap := connectionSnapshot{Available: true, Inbounds: []connectionEntity{{ID: "tun-a", Type: "tun"}, {ID: "socks-a", Type: "socks"}, {ID: "socks-b", Type: "socks"}}, Connections: []coreConnection{mk("tun/tun-a", "192.168.1.12"), mk("tun/tun-a", "::ffff:192.168.1.12"), mk("socks/socks-a", "127.0.0.1"), mk("socks/socks-b", "127.0.0.1"), mk("tun/tun-a", ""), mk("tun/unknown", "192.168.1.20")}}
	a.observeClients(snap)
	settings, _ := s.Snapshot()
	if len(settings.PanelDisplay.Clients) != 3 {
		t.Fatalf("clients=%+v", settings.PanelDisplay.Clients)
	}
	w := httptest.NewRecorder()
	a.clientList(w, httptest.NewRequest("GET", "/?id=socks%3Asocks-a", nil))
	var result struct {
		Clients     []clientView     `json:"clients"`
		Connections []coreConnection `json:"connections"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Clients) != 3 || result.Clients[0].Count != 2 || len(result.Connections) != 1 {
		t.Fatalf("%s", w.Body.String())
	}
	post := func(payload string) int {
		w := httptest.NewRecorder()
		a.updateClient(w, httptest.NewRequest("POST", "/", strings.NewReader(payload)))
		return w.Code
	}
	if code := post(`{"id":"socks:socks-a","name":"Телевизор"}`); code != 200 {
		t.Fatal(code)
	}
	if code := post(`{"order":["socks:socks-b","socks:socks-a","tun:192.168.1.12"]}`); code != 200 {
		t.Fatal(code)
	}
	if code := post(`{"order":["socks:socks-b","socks:socks-b","tun:192.168.1.12"]}`); code != 400 {
		t.Fatal(code)
	}
	loaded := NewStore(s.dir)
	if err := loaded.Load(); err != nil {
		t.Fatal(err)
	}
	settings, _ = loaded.Snapshot()
	if settings.PanelDisplay.Clients[0].ID != "socks:socks-b" || settings.PanelDisplay.Clients[1].Name != "Телевизор" {
		t.Fatalf("%+v", settings.PanelDisplay.Clients)
	}
	a.clients.mu.Lock()
	a.clients.sampled = time.Now().Add(-time.Minute)
	a.clients.mu.Unlock()
	w = httptest.NewRecorder()
	a.clientList(w, httptest.NewRequest("GET", "/", nil))
	if !bytes.Contains(w.Body.Bytes(), []byte(`"available":false`)) {
		t.Fatal(w.Body.String())
	}
}
func TestClient170BackupValidation(t *testing.T) {
	cases := [][]ClientRecord{{{ID: "tun:192.168.1.12", FirstSeen: 1, LastSeen: 2}, {ID: "socks:abc", Name: "Имя", FirstSeen: 1, LastSeen: 2}}, {{ID: "tun:not-ip"}}, {{ID: "socks:"}}, {{ID: "socks:a"}, {ID: "socks:a"}}, {{ID: "socks:a", Name: "bad\nname"}}, {{ID: "socks:a", FirstSeen: 2, LastSeen: 1}}}
	for i, c := range cases {
		err := validateClientRecords(c)
		if (err == nil) != (i == 0) {
			t.Fatalf("%d %v", i, err)
		}
	}
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	settings, _ := s.Snapshot()
	core := filepath.Join(s.dir, "core")
	if err := os.WriteFile(core, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(v *Settings) {
		v.CorePath = core
		v.ConfigDir = s.dir
		v.LogFile = filepath.Join(s.dir, "log")
		v.Inbounds = []ManagedInbound{}
	}); err != nil {
		t.Fatal(err)
	}
	settings, _ = s.Snapshot()
	settings.PanelDisplay.Clients = cases[0]
	profiles := []Profile{}
	data, _ := json.Marshal(backupData{Settings: &settings, Profiles: &profiles})
	w := httptest.NewRecorder()
	a.restoreBackup(w, httptest.NewRequest("POST", "/", bytes.NewReader(data)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	got, _ := s.Snapshot()
	if len(got.PanelDisplay.Clients) != 2 || got.PanelDisplay.Clients[1].Name != "Имя" {
		t.Fatal(got.PanelDisplay.Clients)
	}
	settings.PanelDisplay.Clients = cases[1]
	data, _ = json.Marshal(backupData{Settings: &settings, Profiles: &profiles})
	w = httptest.NewRecorder()
	a.restoreBackup(w, httptest.NewRequest("POST", "/", bytes.NewReader(data)))
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	got, _ = s.Snapshot()
	if len(got.PanelDisplay.Clients) != 2 {
		t.Fatal("invalid backup changed settings")
	}
}
