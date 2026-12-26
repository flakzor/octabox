package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCoreStatusEndpoint(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	req := httptest.NewRequest("GET", "/api/core/status", nil)
	unauth := httptest.NewRecorder()
	a.auth(http.HandlerFunc(a.coreStatus)).ServeHTTP(unauth, req)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status %d", unauth.Code)
	}
	w := httptest.NewRecorder()
	a.coreStatus(w, req)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d cache=%q", w.Code, w.Header().Get("Cache-Control"))
	}
	var got map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	running, pid, _, _ := coreRunner.Running()
	if got["running"] != running || got["pid"] != float64(pid) || len(got) != 3 {
		t.Fatalf("unexpected fields: %#v", got)
	}
}
