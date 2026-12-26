package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSlowBodiesDoNotHoldSettingsLock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*App, http.ResponseWriter, *http.Request)
	}{
		{"restore", (*App).restoreBackup}, {"import", (*App).importLink}, {"profile", (*App).upsertProfile}, {"settings", (*App).updateSettings}, {"link", (*App).regenerateLink}, {"inbound", (*App).inboundAction},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{store: NewStore(t.TempDir())}
			b := &auditSlowBody{entered: make(chan struct{}), release: make(chan struct{})}
			req := httptest.NewRequest("POST", "/", nil)
			req.Body = b
			done := make(chan struct{})
			go func() { defer close(done); tc.handler(a, httptest.NewRecorder(), req) }()
			<-b.entered
			held := !a.settingsMu.TryLock()
			if !held {
				a.settingsMu.Unlock()
			}
			close(b.release)
			<-done
			if held {
				t.Fatal("reading unfinished body while holding settings mutex")
			}
		})
	}
}
