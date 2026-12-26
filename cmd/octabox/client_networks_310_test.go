package main

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestClientNetworks310Validation(t *testing.T) {
	good, err := normalizeClientNetworks([]string{"192.168.5.12/24", "192.168.5.0/24", "10.0.0.0/8", "fd00:abcd::1/64"})
	if err != nil || !reflect.DeepEqual(good, []string{"192.168.5.0/24", "10.0.0.0/8", "fd00:abcd::/64"}) {
		t.Fatalf("%v %v", good, err)
	}
	for _, bad := range []string{"77.94.203.0/24", "0.0.0.0/0", "192.168.0.0/15", "10.0.0.1", "127.0.0.0/8", "2001:db8::/32", "::ffff:192.168.1.0/120"} {
		if _, err := normalizeClientNetworks([]string{bad}); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
func TestClientNetworks310FilteringAndPersistence(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s, clients: &clientManager{}}
	if err := s.UpdateSettings(func(v *Settings) {
		v.PanelDisplay.Clients = []ClientRecord{{ID: "tun:77.94.203.140", Name: "public"}, {ID: "tun:10.10.0.2", Name: "private"}, {ID: "tun:192.168.1.10", Name: "lan"}, {ID: "socks:abc", Name: "SOCKS"}}
	}); err != nil {
		t.Fatal(err)
	}
	mk := func(ip string) coreConnection {
		var c coreConnection
		c.Metadata.Type = "tun/t"
		c.Metadata.SourceIP = ip
		return c
	}
	snap := connectionSnapshot{Available: true, Inbounds: []connectionEntity{{ID: "t", Type: "tun"}}, Connections: []coreConnection{mk("77.94.203.140"), mk("10.10.0.2"), mk("192.168.1.10"), mk("192.168.1.22")}}
	a.observeClients(snap)
	get := func() []clientView {
		w := httptest.NewRecorder()
		a.clientList(w, httptest.NewRequest("GET", "/", nil))
		var v struct {
			Clients []clientView `json:"clients"`
		}
		if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v.Clients
	}
	ids := func(v []clientView) []string {
		out := []string{}
		for _, c := range v {
			out = append(out, c.ID)
		}
		return out
	}
	if got := ids(get()); !reflect.DeepEqual(got, []string{"tun:10.10.0.2", "tun:192.168.1.10", "socks:abc", "tun:192.168.1.22"}) {
		t.Fatal(got)
	}
	post := func(body string) int {
		w := httptest.NewRecorder()
		a.updatePanelDisplay(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		return w.Code
	}
	if post(`{"clientNetworks":["192.168.1.5/24"]}`) != 200 {
		t.Fatal("save")
	}
	if got := ids(get()); !reflect.DeepEqual(got, []string{"tun:192.168.1.10", "socks:abc", "tun:192.168.1.22"}) {
		t.Fatal(got)
	}
	w := httptest.NewRecorder()
	a.updateClient(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"order":["socks:abc","tun:192.168.1.22","tun:192.168.1.10"]}`)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	loaded := NewStore(s.dir)
	if e := loaded.Load(); e != nil {
		t.Fatal(e)
	}
	settings, _ := loaded.Snapshot()
	if !reflect.DeepEqual(settings.PanelDisplay.ClientNetworks, []string{"192.168.1.0/24"}) || len(settings.PanelDisplay.Clients) != 5 {
		t.Fatal(settings.PanelDisplay)
	}
	if post(`{"clientNetworks":["0.0.0.0/0"]}`) != 400 {
		t.Fatal("invalid accepted")
	}
	if post(`{"clientNetworks":[]}`) != 200 {
		t.Fatal("clear")
	}
	if got := ids(get()); !reflect.DeepEqual(got, []string{"tun:10.10.0.2", "socks:abc", "tun:192.168.1.22", "tun:192.168.1.10"}) {
		t.Fatal(got)
	}
}
func TestClientNetworks310DoesNotAffectCore(t *testing.T) {
	s := DefaultSettings()
	a, e := buildConfig(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	s.PanelDisplay.ClientNetworks = []string{"192.168.1.0/24"}
	b, e := buildConfig(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("core changed")
	}
}
func TestClientNetworks310ObserverSkipsOutsideRange(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if e := s.UpdateSettings(func(v *Settings) { v.PanelDisplay.ClientNetworks = []string{"192.168.1.0/24"} }); e != nil {
		t.Fatal(e)
	}
	a := &App{store: s, clients: &clientManager{}}
	mk := func(ip string) coreConnection {
		var c coreConnection
		c.Metadata.Type = "tun/t"
		c.Metadata.SourceIP = ip
		return c
	}
	a.observeClients(connectionSnapshot{Available: true, Inbounds: []connectionEntity{{ID: "t", Type: "tun"}}, Connections: []coreConnection{mk("77.94.203.140"), mk("10.10.0.2"), mk("192.168.1.20")}})
	v, _ := s.Snapshot()
	if len(v.PanelDisplay.Clients) != 1 || v.PanelDisplay.Clients[0].ID != "tun:192.168.1.20" {
		t.Fatalf("unexpected: %+v", v.PanelDisplay.Clients)
	}
}
