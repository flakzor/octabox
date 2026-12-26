package main

import (
	"bytes"
	"crypto/sha256"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type auditSlowBody struct {
	entered chan struct{}
	release chan struct{}
}

func (b *auditSlowBody) Read(p []byte) (int, error) {
	select {
	case <-b.entered:
	default:
		close(b.entered)
	}
	<-b.release
	return 0, io.EOF
}
func (b *auditSlowBody) Close() error { return nil }

func TestSlowLoginDoesNotBlockExistingSession(t *testing.T) {
	d := t.TempDir()
	h := []byte("test password hash")
	if err := os.WriteFile(filepath.Join(d, "password.hash"), h, 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{store: NewStore(d)}
	a.authData.sessions = map[string]session{"existing": {hash: sha256.Sum256(h), expires: time.Now().Add(time.Hour)}}
	slow := &auditSlowBody{entered: make(chan struct{}), release: make(chan struct{})}
	done := make(chan struct{})
	req := httptest.NewRequest("POST", "/api/login", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Body = slow
	go func() { defer close(done); a.login(httptest.NewRecorder(), req) }()
	<-slow.entered
	defer func() { close(slow.release); <-done }()
	responded := make(chan int, 1)
	go func() {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.AddCookie(&http.Cookie{Name: "octabox_session", Value: "existing"})
		w := httptest.NewRecorder()
		a.auth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
		responded <- w.Code
	}()
	select {
	case c := <-responded:
		if c != 204 {
			t.Fatalf("got %d", c)
		}
	case <-time.After(400 * time.Millisecond):
		t.Fatal("unfinished login body blocks authenticated request")
	}
}

func TestSlowPasswordBodiesDoNotHoldAuthMutex(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*App, http.ResponseWriter, *http.Request)
	}{
		{"setup", (*App).setupPassword}, {"change", (*App).changePassword},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			a := &App{store: NewStore(d)}
			if tc.name == "change" {
				if err := os.WriteFile(a.passwordFile(), []byte("hash"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			b := &auditSlowBody{entered: make(chan struct{}), release: make(chan struct{})}
			req := httptest.NewRequest("POST", "http://router.local/api/"+tc.name, nil)
			req.Header.Set("Content-Type", "application/json")
			req.Body = b
			done := make(chan struct{})
			go func() { defer close(done); tc.handler(a, httptest.NewRecorder(), req) }()
			<-b.entered
			held := !a.authData.mu.TryLock()
			if !held {
				a.authData.mu.Unlock()
			}
			close(b.release)
			<-done
			if held {
				t.Fatal("reading unfinished body while holding auth mutex")
			}
		})
	}
}

type auditPausedJSON struct {
	entered chan struct{}
	release chan struct{}
	reader  *strings.Reader
}

func (b *auditPausedJSON) Read(p []byte) (int, error) {
	select {
	case <-b.entered:
	default:
		close(b.entered)
	}
	<-b.release
	return b.reader.Read(p)
}
func (b *auditPausedJSON) Close() error { return nil }
func TestPasswordChangeRejectsSessionRevokedDuringBody(t *testing.T) {
	d := t.TempDir()
	a := &App{store: NewStore(d)}
	h, err := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.passwordFile(), h, 0600); err != nil {
		t.Fatal(err)
	}
	a.authData.sessions = map[string]session{"existing": {hash: sha256.Sum256(h), expires: time.Now().Add(time.Hour)}}
	b := &auditPausedJSON{entered: make(chan struct{}), release: make(chan struct{}), reader: strings.NewReader(`{"current":"old-password-123","password":"new-password-456","confirm":"new-password-456"}`)}
	req := httptest.NewRequest("POST", "http://router/api/change-password", nil)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "octabox_session", Value: "existing"})
	req.Body = b
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); a.routes().ServeHTTP(w, req) }()
	<-b.entered
	a.authData.mu.Lock()
	delete(a.authData.sessions, "existing")
	a.authData.mu.Unlock()
	close(b.release)
	<-done
	if w.Code != 401 {
		t.Fatalf("revoked session changed password: status %d %s", w.Code, w.Body.String())
	}
	actual, err := os.ReadFile(a.passwordFile())
	if err != nil || !bytes.Equal(actual, h) {
		t.Fatal("password changed", err)
	}
}
