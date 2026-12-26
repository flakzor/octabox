package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func setupRequest(a *App, pass, confirm, origin, contentType string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"password": pass, "confirm": confirm})
	r := httptest.NewRequest("POST", "http://router.local:9090/api/setup", bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	a.setupPassword(w, r)
	return w
}
func TestWebPasswordSetup(t *testing.T) {
	s := NewStore(t.TempDir())
	a := &App{store: s}
	w := httptest.NewRecorder()
	a.setupStatus(w, httptest.NewRequest("GET", "/api/setup-status", nil))
	if !bytes.Contains(w.Body.Bytes(), []byte(`"needsSetup":true`)) {
		t.Fatal(w.Body)
	}
	for _, tc := range []struct {
		p, c, o, ct string
		code        int
	}{{"short", "short", "", "application/json", 400}, {"1234567", "1234567", "", "application/json", 400}, {"twelve-characters", "wrong", "", "application/json", 400}, {"twelve-characters", "twelve-characters", "http://evil.example", "application/json", 403}, {"twelve-characters", "twelve-characters", "", "text/plain", 415}} {
		w = setupRequest(a, tc.p, tc.c, tc.o, tc.ct)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body)
		}
	}
	w = setupRequest(a, "first-password-123", "first-password-123", "http://router.local:9090", "application/json; charset=utf-8")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	data, err := os.ReadFile(a.passwordFile())
	if err != nil || bcrypt.CompareHashAndPassword(data, []byte("first-password-123")) != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(a.passwordFile())
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if w = setupRequest(a, "second-password-456", "second-password-456", "", "application/json"); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	data2, _ := os.ReadFile(a.passwordFile())
	if !bytes.Equal(data, data2) {
		t.Fatal("password replaced")
	}
	w = httptest.NewRecorder()
	a.setupStatus(w, httptest.NewRequest("GET", "/api/setup-status", nil))
	if !bytes.Contains(w.Body.Bytes(), []byte(`"needsSetup":false`)) {
		t.Fatal(w.Body)
	}
}
func TestConcurrentInitialSetupNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	apps := []*App{{store: NewStore(dir)}, {store: NewStore(dir)}}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range apps {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			password := []string{"one-password-123", "two-password-456"}[i]
			codes[i] = setupRequest(apps[i], password, password, "", "application/json").Code
		}(i)
	}
	wg.Wait()
	if !((codes[0] == 200 && codes[1] == 409) || (codes[0] == 409 && codes[1] == 200)) {
		t.Fatal(codes)
	}
	hash, err := os.ReadFile(filepath.Join(dir, "password.hash"))
	if err != nil {
		t.Fatal(err)
	}
	chosen := []string{"one-password-123", "two-password-456"}
	for i, p := range chosen {
		if (bcrypt.CompareHashAndPassword(hash, []byte(p)) == nil) != (codes[i] == 200) {
			t.Fatal("incorrect winner", codes)
		}
	}
}

func TestWebPasswordSetupMinLength8(t *testing.T) {
	s := NewStore(t.TempDir())
	a := &App{store: s}
	if w := setupRequest(a, "1234567", "1234567", "", "application/json"); w.Code != 400 {
		t.Fatal("7-char password accepted", w.Code, w.Body)
	}
	if w := setupRequest(a, "passw0rd", "passw0rd", "http://router.local:9090", "application/json"); w.Code != 200 {
		t.Fatal("8-char password rejected", w.Code, w.Body)
	}
}
