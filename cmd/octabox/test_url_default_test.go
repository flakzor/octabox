package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultTestURLAndSavedSettings(t *testing.T) {
	const want = "https://gstatic.com/generate_204"
	if got := DefaultSettings().TestURL; got != want {
		t.Fatalf("default: %q", got)
	}
	dir := t.TempDir()
	store := NewStore(dir)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, expected string }{{"", want}, {"https://www.gstatic.com/generate_204", "https://www.gstatic.com/generate_204"}, {"https://example.org/check", "https://example.org/check"}} {
		settings, _ := store.Snapshot()
		settings.TestURL = tc.input
		if settings.TestURL2 == tc.input {
			settings.TestURL2 = defaultSecondURL(tc.input)
		}

		b, err := json.Marshal(settings)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		(&App{store: store}).updateSettings(rec, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
		if rec.Code != 200 {
			t.Fatalf("input %q: %d %s", tc.input, rec.Code, rec.Body.String())
		}
		reloaded := NewStore(dir)
		if err := reloaded.Load(); err != nil {
			t.Fatal(err)
		}
		got, _ := reloaded.Snapshot()
		if got.TestURL != tc.expected {
			t.Fatalf("input %q: got %q want %q", tc.input, got.TestURL, tc.expected)
		}
	}
}

func TestDefaultSecondProviderAndExistingValue(t *testing.T) {
	for _, tc := range []struct{ first, want string }{
		{"https://gstatic.com/generate_204", defaultSecondTestURL},
		{"https://www.gstatic.com/generate_204", defaultSecondTestURL},
		{"https://WWW.GSTATIC.COM:443/other", defaultSecondTestURL},
		{"https://cp.cloudflare.com/generate_204", defaultTestURL},
		{"https://notgstatic.com/generate_204", defaultSecondTestURL},
	} {
		if got := defaultSecondURL(tc.first); got != tc.want {
			t.Errorf("%s: %s != %s", tc.first, got, tc.want)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"testUrl":"https://gstatic.com/generate_204","testUrl2":"https://www.gstatic.com/generate_204"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	s, _ := store.Snapshot()
	if s.TestURL2 != legacyGoogleURL326 {
		t.Fatalf("changed previously saved URL: %s", s.TestURL2)
	}
}
