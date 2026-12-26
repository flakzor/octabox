package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGeoPointerFormatAndScheduling(t *testing.T) {
	p := "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 15836216\n"
	if !geoPointerPattern.MatchString(p) {
		t.Fatal("valid LFS pointer not recognized")
	}
	d := t.TempDir()
	g := newGeoManager(d)
	defer g.close()
	now := time.Now()
	if !g.due(now, true) || g.due(now, false) {
		t.Fatal("initial or disabled scheduling")
	}
	g.mu.Lock()
	g.state.LastAttempt = now
	g.mu.Unlock()
	if g.due(now.Add(4*time.Minute), true) || !g.due(now.Add(6*time.Minute), true) {
		t.Fatal("failed attempt retry")
	}
	if code, _ := g.lookup("192.168.1.12"); code != "" {
		t.Fatal("private IP should not have country")
	}
}
func TestGeoRealDatabaseAtomicUpdate(t *testing.T) {
	path := os.Getenv("SBX_TEST_GEO_MMDB")
	if path == "" {
		t.Skip("set SBX_TEST_GEO_MMDB to a real country database")
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	bad := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pointer" {
			fmt.Fprintf(w, "version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sum, len(payload))
			return
		}
		if bad {
			_, _ = io.WriteString(w, "not a database")
			return
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	g := newGeoManager(t.TempDir())
	defer g.close()
	g.client = server.Client()
	g.pointerURL = server.URL + "/pointer"
	g.dataURL = server.URL + "/data"
	if err = g.download(context.Background()); err != nil {
		t.Fatal(err)
	}
	code, _ := g.lookup("8.8.8.8")
	if len(code) != 2 {
		t.Fatalf("missing real country %q", code)
	}
	before, err := os.ReadFile(filepath.Join(g.dir, "geo-country.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	bad = true
	if err = g.download(context.Background()); err == nil {
		t.Fatal("invalid update accepted")
	}
	after, _ := os.ReadFile(filepath.Join(g.dir, "geo-country.mmdb"))
	if sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("failed update replaced old database")
	}
	if result, _ := g.lookup("8.8.8.8"); result != code {
		t.Fatal("old reader no longer usable")
	}
	g.mu.Lock()
	g.state.LastSuccess = time.Now()
	g.state.LastAttempt = time.Now().Add(-2 * time.Hour)
	g.mu.Unlock()
	if g.due(time.Now(), true) || !g.due(time.Now().Add(8*24*time.Hour), true) {
		t.Fatal("weekly schedule")
	}
}

func TestGeoLiveDownload(t *testing.T) {
	if os.Getenv("SBX_TEST_GEO_LIVE") != "1" {
		t.Skip("live download is opt-in")
	}
	g := newGeoManager(t.TempDir())
	defer g.close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := g.download(ctx); err != nil {
		t.Fatal(err)
	}
	code, name := g.lookup("8.8.8.8")
	if len(code) != 2 {
		t.Fatalf("lookup failed: %q %q", code, name)
	}
	t.Logf("live HTTPS download, hash, MMDB and lookup: %s %s", code, name)
}
