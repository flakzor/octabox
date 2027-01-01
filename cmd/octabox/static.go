package main

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

// Статика панели отдаётся с двух улучшений поверх FileServer:
//   - gzip для текстовых ассетов (JS/CSS/HTML/SVG), если клиент умеет:
//     сначала предсжатый при сборке .gz, на лету — только как fallback;
//   - долговременный кэш для версионированных ассетов (?v=<version>):
//     при обновлении панели версия меняется и браузер сам запросит свежие
//     файлы, а без параметра ?v= ничего не кэшируется (no-store из
//     securityHeaders не перекрывается).

func compressibleStaticPath(path string) bool {
	p := strings.ToLower(path)
	switch {
	case strings.HasSuffix(p, ".js"),
		strings.HasSuffix(p, ".css"),
		strings.HasSuffix(p, ".html"),
		strings.HasSuffix(p, ".svg"),
		strings.HasSuffix(p, ".json"),
		strings.HasSuffix(p, ".txt"):
		return true
	}
	return false
}

func versionedStaticAsset(path string) bool {
	p := strings.ToLower(path)
	switch {
	case strings.HasSuffix(p, ".js"),
		strings.HasSuffix(p, ".css"),
		strings.HasSuffix(p, ".woff"),
		strings.HasSuffix(p, ".woff2"),
		strings.HasSuffix(p, ".svg"):
		return true
	}
	return false
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer *gzip.Writer
}

func (g gzipResponseWriter) Write(p []byte) (int, error) {
	return g.writer.Write(p)
}

func gzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead || r.Header.Get("Range") != "" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			!compressibleStaticPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Del("Content-Length")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		next.ServeHTTP(gzipResponseWriter{w, gz}, r)
	})
}

// precompressedHandler serves the .gz siblings that scripts/build-web.sh
// prebuilds next to the compressible web assets, so a request costs a
// memory copy instead of a fresh gzip pass. When the .gz is missing (or
// the client cannot use it) the request falls through to the runtime
// gzipHandler below, keeping the old behaviour as a safety net.
// ServeContent derives the Content-Type from the original (uncompressed)
// name and handles Content-Length/HEAD semantics for us.
func precompressedHandler(fsys fs.FS, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Range") != "" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			!compressibleStaticPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		data, err := fs.ReadFile(fsys, name+".gz")
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	})
}

func staticCacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			versionedStaticAsset(r.URL.Path) &&
			r.URL.Query().Get("v") == version && version != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		next.ServeHTTP(w, r)
	})
}
