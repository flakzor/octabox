package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSpeedServersWhitelist(t *testing.T) {
	for _, id := range []string{"libre-ams", "libre-lon", "libre-fra", "libre-prg", "libre-beg", "truefilesize"} {
		if s, ok := lookupSpeedServer(id); !ok || s.target == "" {
			t.Fatal(id)
		}
	}
	for _, id := range []string{"http://127.0.0.1/", "ovh", "hetzner", "cloudflare", "other"} {
		if _, ok := lookupSpeedServer(id); ok {
			t.Fatal(id)
		}
		a := &App{store: NewStore(t.TempDir())}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/speed-test", strings.NewReader(fmt.Sprintf(`{"target":"x","server":%q}`, id)))
		a.speedTestProfile(w, r)
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}
func TestSpeedRangeProtocol(t *testing.T) {
	for _, mode := range []string{"ok", "bad-range", "ignored", "error"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") != "bytes=0-1023" {
					t.Errorf("range %q", r.Header.Get("Range"))
				}
				w.Header().Set("Content-Type", "application/octet-stream")
				switch mode {
				case "error":
					w.WriteHeader(429)
					return
				case "ignored":
					w.WriteHeader(200)
					return
				case "bad-range":
					w.Header().Set("Content-Range", "bytes 1-1024/5000")
				default:
					w.Header().Set("Content-Range", "bytes 0-1023/5000")
				}
				w.Header().Set("Content-Length", "1024")
				w.WriteHeader(206)
				_, _ = w.Write(make([]byte, 1024))
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			port := speedMockSOCKS(t, u.Host)
			code, n, _, err := socksDownloadConfigured(context.Background(), port, srv.URL, 5*time.Second, nil, "u", "p", 1024, true)
			if mode == "ok" {
				if err != nil || n != 1024 || code != 206 {
					t.Fatal(code, n, err)
				}
			} else if err == nil {
				t.Fatal("bad response accepted", mode)
			}
		})
	}
}
func TestSpeedRealAlternateServers(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" || os.Getenv("SPEED_ALTERNATES") != "1" {
		t.Skip("real alternate test not enabled")
	}
	for _, id := range []string{"libre-ams", "libre-lon", "libre-fra", "libre-prg", "libre-beg", "truefilesize"} {
		t.Run(id, func(t *testing.T) {
			s := DefaultSettings()
			s.CorePath = core
			s.ConfigDir = t.TempDir()
			s.Inbounds = []ManagedInbound{}
			result, err := coreRunner.SpeedTestWithStreams(context.Background(), s, nil, "direct", id, 5)
			if err != nil || result["ok"] != true {
				t.Fatalf("server=%s status=%v error=%v bytes=%v err=%v", id, result["httpCode"], result["error"], result["downloadBytes"], err)
			}
			t.Logf("%s bytes=%v Mbps=%v", id, result["downloadBytes"], result["downloadMbps"])
		})
	}
}
