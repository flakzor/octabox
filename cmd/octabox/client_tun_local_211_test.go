package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTunLocalClientsHiddenPreservedAndReordered(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(v *Settings) {
		v.Inbounds = []ManagedInbound{{ID: "tun-a", Type: "tun", Enabled: true, Address: "172.31.255.1/30, fd00::1/126"}}
		v.PanelDisplay.Clients = []ClientRecord{{ID: "tun:172.31.255.1", Name: "preserve"}, {ID: "tun:172.31.255.2"}, {ID: "tun:192.168.1.4"}}
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s, clients: &clientManager{}}
	mk := func(ip string) coreConnection {
		var c coreConnection
		c.Metadata.Type = "tun/tun-a"
		c.Metadata.SourceIP = ip
		return c
	}
	snap := connectionSnapshot{Available: true, Inbounds: []connectionEntity{{ID: "tun-a", Type: "tun"}}, Connections: []coreConnection{mk("172.31.255.1"), mk("fd00::1"), mk("172.31.255.2"), mk("192.168.1.4")}}
	a.observeClients(snap)
	settings, _ := s.Snapshot()
	if len(settings.PanelDisplay.Clients) != 3 {
		t.Fatalf("unexpected persistence: %+v", settings.PanelDisplay.Clients)
	}
	w := httptest.NewRecorder()
	a.clientList(w, httptest.NewRequest("GET", "/?id=tun%3A172.31.255.1", nil))
	var result struct {
		Clients     []clientView     `json:"clients"`
		Connections []coreConnection `json:"connections"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Clients) != 2 || result.Clients[0].ID != "tun:172.31.255.2" || result.Clients[0].Count != 1 || len(result.Connections) != 0 {
		t.Fatalf("list=%s", w.Body.String())
	}
	w = httptest.NewRecorder()
	a.updateClient(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"order":["tun:192.168.1.4","tun:172.31.255.2"]}`)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	settings, _ = s.Snapshot()
	if settings.PanelDisplay.Clients[0].Name != "preserve" || settings.PanelDisplay.Clients[1].ID != "tun:192.168.1.4" {
		t.Fatal(settings.PanelDisplay.Clients)
	}
	// If the configured interface address changes, the saved record remains available.
	if err := s.UpdateSettings(func(v *Settings) { v.Inbounds[0].Address = "172.31.200.1/30" }); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	a.clientList(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), "preserve") {
		t.Fatal(w.Body.String())
	}
}

func TestTunLocalIPv6LegacyAndBadCIDR(t *testing.T) {
	s := Settings{Tun: TunSettings{Address: "172.31.250.1/30, fd00::1/126,invalid"}}
	ids := tunInterfaceClientIDs(s)
	if !ids["tun:172.31.250.1"] || !ids["tun:fd00::1"] || ids["tun:172.31.250.2"] || len(ids) != 2 {
		t.Fatal(ids)
	}
}
