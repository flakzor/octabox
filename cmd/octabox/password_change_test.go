package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestChangePasswordAndRevokeAllSessions(t *testing.T) {
	dir := t.TempDir()
	a := &App{store: NewStore(dir)}
	hash, _ := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.MinCost)
	if err := os.WriteFile(a.passwordFile(), hash, 0600); err != nil {
		t.Fatal(err)
	}
	login := func(password string) (int, *http.Cookie) {
		req := httptest.NewRequest("POST", "http://router:9090/api/login", strings.NewReader(`{"password":"`+password+`"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if len(w.Result().Cookies()) > 0 {
			return w.Code, w.Result().Cookies()[0]
		}
		return w.Code, nil
	}
	_, c1 := login("old-password-123")
	_, c2 := login("old-password-123")
	if c1 == nil || c2 == nil {
		t.Fatal("login failed")
	}
	send := func(cookie *http.Cookie, current, password, confirm, origin, ct string) int {
		data, _ := json.Marshal(map[string]string{"current": current, "password": password, "confirm": confirm})
		req := httptest.NewRequest("POST", "http://router:9090/api/change-password", bytes.NewReader(data))
		req.Header.Set("Content-Type", ct)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w.Code
	}
	for _, tc := range []struct {
		c                           *http.Cookie
		cur, p, confirm, origin, ct string
		want                        int
	}{
		{nil, "old-password-123", "new-password-456", "new-password-456", "", "application/json", 401},
		{c1, "old-password-123", "new-password-456", "new-password-456", "http://evil", "application/json", 403},
		{c1, "old-password-123", "new-password-456", "new-password-456", "", "text/plain", 415},
		{c1, "bad", "new-password-456", "new-password-456", "", "application/json", 403},
		{c1, "old-password-123", "short", "short", "", "application/json", 400},
		{c1, "old-password-123", "1234567", "1234567", "", "application/json", 400},
		{c1, "old-password-123", "new-password-456", "does-not-match", "", "application/json", 400},
	} {
		if code := send(tc.c, tc.cur, tc.p, tc.confirm, tc.origin, tc.ct); code != tc.want {
			t.Fatalf("got %d want %d", code, tc.want)
		}
	}
	if code := send(c1, "old-password-123", "new-password-456", "new-password-456", "http://router:9090", "application/json"); code != 200 {
		t.Fatalf("change failed %d", code)
	}
	for _, cookie := range []*http.Cookie{c1, c2} {
		req := httptest.NewRequest("GET", "/api/state", nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatal("session survived", w.Code)
		}
	}
	if code, _ := login("old-password-123"); code != 401 {
		t.Fatal("old password works", code)
	}
	if code, _ := login("new-password-456"); code != 200 {
		t.Fatal("new password fails", code)
	}
	info, _ := os.Stat(filepath.Join(dir, "password.hash"))
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
}
func TestWebListenValidation(t *testing.T) {
	for _, s := range []string{"0.0.0.0:9090", "127.0.0.1:1234", "192.168.1.1:9090", "[::1]:9090", "[::]:9090"} {
		if err := validateWebListen(s); err != nil {
			t.Fatal(s, err)
		}
	}
	for _, s := range []string{"воалы:9090", "192.168.1.1", "0.0.0.0:0", "127.0.0.1:65536", "example.com:9090", ":9090", "0.0.0.0:bad"} {
		if err := validateWebListen(s); err == nil {
			t.Fatal("accepted", s)
		}
	}
}

func TestPasswordLockAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	unlock, err := passwordFileLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	acquired := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		release, e := passwordFileLock(dir)
		if e != nil {
			done <- e
			return
		}
		close(acquired)
		release()
		done <- nil
	}()
	select {
	case <-acquired:
		unlock()
		t.Fatal("concurrent lock acquired prematurely")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("lock did not release")
	}
}

func TestChangePasswordMinLength8(t *testing.T) {
	dir := t.TempDir()
	a := &App{store: NewStore(dir)}
	hash, _ := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.MinCost)
	if err := os.WriteFile(a.passwordFile(), hash, 0600); err != nil {
		t.Fatal(err)
	}
	login := func(password string) (*http.Cookie, int) {
		data, _ := json.Marshal(map[string]string{"password": password})
		req := httptest.NewRequest("POST", "http://router:9090/api/login", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			return cookies[0], w.Code
		}
		return nil, w.Code
	}
	change := func(cookie *http.Cookie, current, password string) int {
		data, _ := json.Marshal(map[string]string{"current": current, "password": password, "confirm": password})
		req := httptest.NewRequest("POST", "http://router:9090/api/change-password", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://router:9090")
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w.Code
	}
	cookie, code := login("old-password-123")
	if cookie == nil {
		t.Fatal("login failed", code)
	}
	if code := change(cookie, "old-password-123", "1234567"); code != 400 {
		t.Fatal("7-char new password accepted", code)
	}
	if code := change(cookie, "old-password-123", "newpass8"); code != 200 {
		t.Fatal("8-char new password rejected", code)
	}
	if newCookie, code := login("newpass8"); newCookie == nil || code != 200 {
		t.Fatal("login with new 8-char password failed", code)
	}
}
