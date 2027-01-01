package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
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

func TestPrecompressedHandler(t *testing.T) {
	plain := strings.Repeat("octabox ", 100)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte(plain)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	// app.js has a prebuilt .gz; style.css intentionally does not.
	fsys := fstest.MapFS{
		"app.js":     {Data: []byte(plain)},
		"app.js.gz":  {Data: buf.Bytes()},
		"style.css":  {Data: []byte(plain)},
	}
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("fallback"))
	})
	h := precompressedHandler(fsys, fallback)

	// Gzip-capable GET for an asset with .gz: served verbatim, typed by
	// the original name (never application/gzip).
	req := httptest.NewRequest("GET", "/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("expected gzip encoding, got %q", got)
	}
	if !bytes.Equal(w.Body.Bytes(), buf.Bytes()) {
		t.Fatal("prebuilt .gz bytes not served verbatim")
	}
	if ct := w.Header().Get("Content-Type"); ct == "" || strings.Contains(ct, "gzip") {
		t.Fatalf("Content-Type must describe the asset, got %q", ct)
	}

	// Without Accept-Encoding the fallback handler serves the request.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/app.js", nil))
	if w.Body.String() != "fallback" {
		t.Fatalf("expected fallback without Accept-Encoding, got %q", w.Body.String())
	}

	// Missing .gz sibling: runtime fallback, not an error.
	req = httptest.NewRequest("GET", "/style.css", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Body.String() != "fallback" {
		t.Fatalf("expected fallback when .gz missing, got %q", w.Body.String())
	}

	// Range requests keep the old path (fallback handles encoding).
	req = httptest.NewRequest("GET", "/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-10")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Body.String() != "fallback" {
		t.Fatalf("expected fallback for range request, got %q", w.Body.String())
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
