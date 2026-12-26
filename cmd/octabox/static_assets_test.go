package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func staticTestHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("octabox ", 100)))
	})
}

func TestGzipHandler(t *testing.T) {
	req := httptest.NewRequest("GET", "/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	gzipHandler(staticTestHandler()).ServeHTTP(w, req)
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip encoding, got %q", w.Header().Get("Content-Encoding"))
	}
	gz, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != strings.Repeat("octabox ", 100) {
		t.Fatalf("decompressed body mismatch: %d bytes", len(data))
	}

	w = httptest.NewRecorder()
	gzipHandler(staticTestHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/app.js", nil))
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("unexpected gzip without Accept-Encoding: %q", w.Header().Get("Content-Encoding"))
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-10")
	gzipHandler(staticTestHandler()).ServeHTTP(w, req)
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("unexpected gzip for range request: %q", w.Header().Get("Content-Encoding"))
	}
}

func TestStaticCacheHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	staticCacheHeaders(staticTestHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/app.js?v="+version, nil))
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("versioned asset not immutable: %q", got)
	}

	w = httptest.NewRecorder()
	staticCacheHeaders(staticTestHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/app.js", nil))
	if got := w.Header().Get("Cache-Control"); strings.Contains(got, "immutable") {
		t.Fatalf("unversioned asset must not be immutable: %q", got)
	}

	w = httptest.NewRecorder()
	staticCacheHeaders(staticTestHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/fonts/inter-0.woff2?v="+version, nil))
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("versioned font not immutable: %q", got)
	}
}
