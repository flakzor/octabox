package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientDelete306(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s, clients: &clientManager{}}
	var c coreConnection
	c.Metadata.Type = "tun/t"
	c.Metadata.SourceIP = "192.168.1.21"
	snap := connectionSnapshot{Available: true, Inbounds: []connectionEntity{{ID: "t", Type: "tun"}}, Connections: []coreConnection{c}}
	a.observeClients(snap)
	if err := a.mutateClientRecords(func(r *[]ClientRecord) (bool, error) {
		(*r)[0].Name = "Телевизор"
		*r = append(*r, ClientRecord{ID: "tun:192.168.1.22", Name: "Другой", FirstSeen: 1, LastSeen: 2})
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	call := func(body string) int {
		w := httptest.NewRecorder()
		a.deleteClient(w, httptest.NewRequest("POST", "/api/clients/delete", strings.NewReader(body)))
		return w.Code
	}
	if call(`{"id":"tun:192.168.1.21"}`) != 400 || call(`{"id":"unknown","confirm":true}`) != 400 {
		t.Fatal("invalid request accepted")
	}
	if call(`{"id":"tun:192.168.1.21","confirm":true}`) != 200 {
		t.Fatal("delete failed")
	}
	v, _ := s.Snapshot()
	if len(v.PanelDisplay.Clients) != 1 || v.PanelDisplay.Clients[0].Name != "Другой" {
		t.Fatal(v.PanelDisplay.Clients)
	}
	reloaded := NewStore(s.dir)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	v, _ = reloaded.Snapshot()
	if len(v.PanelDisplay.Clients) != 1 {
		t.Fatal("deletion not persisted")
	}
	a.observeClients(snap)
	v, _ = s.Snapshot()
	if len(v.PanelDisplay.Clients) != 2 || v.PanelDisplay.Clients[1].ID != "tun:192.168.1.21" || v.PanelDisplay.Clients[1].Name != "" {
		t.Fatalf("active client must reappear: %+v", v.PanelDisplay.Clients)
	}
}
