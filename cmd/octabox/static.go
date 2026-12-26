package main

import (
	"compress/gzip"
	"net/http"
	"strings"
)

// Статика панели отдаётся с двух улучшений поверх FileServer:
//   - gzip для текстовых ассетов (JS/CSS/HTML/SVG), если клиент умеет;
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
