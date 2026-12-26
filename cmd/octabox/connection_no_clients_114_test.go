package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConnectionSnapshotNoDerivedClientData(t *testing.T) {
	var v coreConnection
	if err := json.Unmarshal([]byte(`{"id":"x","clientIP":"192.168.1.2","metadata":{"sourceIP":"127.0.0.1","sourcePort":"1234","destinationIP":"1.1.1.1","destinationPort":"443"}}`), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"clientIP", "clientPort", "sourcePort"} {
		if strings.Contains(string(b), field) {
			t.Fatalf("unexpected %s", field)
		}
	}
	if !strings.Contains(string(b), "destinationPort") {
		t.Fatal("destination port removed")
	}
}
func TestConnectionEventsRouteRemoved(t *testing.T) {
	a := &App{}
	r := httptest.NewRequest("POST", "http://example.test/api/connections-events", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.test")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code == http.StatusOK {
		t.Fatal("event endpoint still exists")
	}
}
