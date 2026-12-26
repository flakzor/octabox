package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWebListenSwitchAndBindFailure(t *testing.T) {
	old, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}
	go srv.Serve(old)
	defer srv.Close()
	store := NewStore(t.TempDir())
	if err = store.Load(); err != nil {
		t.Fatal(err)
	}
	oldAddr := old.Addr().String()
	if err = store.UpdateSettings(func(s *Settings) { s.WebListen = oldAddr; s.Inbounds = nil }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store, web: &webListener{server: srv, current: old}}
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	call := func(address string) *httptest.ResponseRecorder {
		settings, _ := store.Snapshot()
		settings.WebListen = address
		b, _ := json.Marshal(settings)
		w := httptest.NewRecorder()
		a.updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
		return w
	}
	fail := call(occupied.Addr().String())
	if fail.Code != 400 {
		t.Fatalf("occupied port: %d %s", fail.Code, fail.Body.String())
	}
	saved, _ := store.Snapshot()
	if saved.WebListen != oldAddr {
		t.Fatal("changed settings on bind failure")
	}
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get("http://" + oldAddr)
	if err != nil || resp.StatusCode != 204 {
		t.Fatalf("old listener lost: %v", err)
	}
	resp.Body.Close()
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	next := probe.Addr().String()
	probe.Close()
	ok := call(next)
	if ok.Code != 200 {
		t.Fatalf("switch: %d %s", ok.Code, ok.Body.String())
	}
	var result map[string]interface{}
	json.Unmarshal(ok.Body.Bytes(), &result)
	if result["webListenChanged"] != true {
		t.Fatal(result)
	}
	resp, err = client.Get("http://" + next)
	if err != nil || resp.StatusCode != 204 {
		t.Fatalf("new listener: %v", err)
	}
	resp.Body.Close()
	saved, _ = store.Snapshot()
	if saved.WebListen != next {
		t.Fatal(saved.WebListen)
	}
	if c, e := net.DialTimeout("tcp", oldAddr, 100*time.Millisecond); e == nil {
		c.Close()
		t.Fatal("old listener remains open")
	}
}
func TestWebListenerOverride(t *testing.T) {
	w := &webListener{overridden: true}
	if l, e := w.reserve("127.0.0.1:0"); e == nil {
		l.Close()
		t.Fatal("override allowed")
	}
}
