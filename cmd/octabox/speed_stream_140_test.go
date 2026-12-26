package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestSpeedStreamingProbe(t *testing.T) {
	for _, mode := range []string{"chunked", "content-length", "short", "wrong-type"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "wrong-type" {
					w.Header().Set("Content-Type", "text/html")
				} else {
					w.Header().Set("Content-Type", "application/octet-stream")
				}
				if mode == "content-length" {
					w.Header().Set("Content-Length", "1200")
				}
				if mode != "content-length" {
					w.(http.Flusher).Flush()
				}
				n := 1200
				if mode == "short" {
					n = 500
				}
				_, _ = w.Write(make([]byte, n))
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			port := speedMockSOCKS(t, u.Host)
			status, n, _, err := socksDownloadOptions(context.Background(), port, srv.URL, time.Second, nil, "u", "p", 1000, false, true)
			if mode == "chunked" || mode == "content-length" {
				if err != nil || n != 1000 || status != 200 {
					t.Fatal(status, n, err)
				}
			} else if err == nil {
				t.Fatal("expected error", fmt.Sprint(n))
			}
		})
	}
}
