package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Minimal local SOCKS5 server, relaying only to the isolated HTTP fixture.
func speedMockSOCKS(t *testing.T, dest string) int {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				b := make([]byte, 3)
				if _, e := io.ReadFull(c, b); e != nil {
					return
				}
				c.Write([]byte{5, 2})
				h := make([]byte, 2)
				if _, e := io.ReadFull(c, h); e != nil {
					return
				}
				u := make([]byte, int(h[1]))
				if _, e := io.ReadFull(c, u); e != nil {
					return
				}
				if _, e := io.ReadFull(c, h[:1]); e != nil {
					return
				}
				pw := make([]byte, int(h[0]))
				if _, e := io.ReadFull(c, pw); e != nil {
					return
				}
				c.Write([]byte{1, 0})
				h = make([]byte, 4)
				if _, e := io.ReadFull(c, h); e != nil {
					return
				}
				switch h[3] {
				case 1:
					io.CopyN(io.Discard, c, 4)
				case 4:
					io.CopyN(io.Discard, c, 16)
				case 3:
					io.ReadFull(c, h[:1])
					io.CopyN(io.Discard, c, int64(h[0]))
				default:
					return
				}
				io.CopyN(io.Discard, c, 2)
				out, e := net.Dial("tcp", dest)
				if e != nil {
					return
				}
				defer out.Close()
				c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				go io.Copy(out, c)
				io.Copy(c, out)
			}(c)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}
func TestSpeedDownloadProbeAndCancellation(t *testing.T) {
	for _, mode := range []string{"success", "wrongtype", "short", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			started := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "wrongtype" {
					w.Header().Set("Content-Type", "text/html")
				} else {
					w.Header().Set("Content-Type", "application/octet-stream")
				}
				n := speedTestBytes
				if mode == "short" {
					n = 100
				}
				w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				if mode == "cancel" {
					started <- struct{}{}
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
					return
				}
				buf := make([]byte, 32768)
				for n > 0 {
					chunk := int64(len(buf))
					if n < chunk {
						chunk = n
					}
					if _, e := w.Write(buf[:chunk]); e != nil {
						return
					}
					n -= chunk
				}
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			port := speedMockSOCKS(t, u.Host)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type result struct {
				status int
				n      int64
				d      time.Duration
				err    error
			}
			ch := make(chan result, 1)
			go func() {
				status, n, d, err := socksDownloadProbe(ctx, port, srv.URL, 5*time.Second, nil, "u", "p")
				ch <- result{status, n, d, err}
			}()
			if mode == "cancel" {
				select {
				case <-started:
				case <-time.After(2 * time.Second):
					t.Fatal("server did not start")
				}
				cancel()
			}
			select {
			case r := <-ch:
				if mode == "success" {
					if r.err != nil || r.n != speedTestBytes || r.d <= 0 || r.status != 200 {
						t.Fatalf("%+v", r)
					}
				} else if r.err == nil {
					t.Fatal("expected error", fmt.Sprint(r))
				}
			case <-time.After(2 * time.Second):
				t.Fatal("probe did not stop")
			}
		})
	}
}

func TestSpeedTestCancellationCleansCore(t *testing.T) {
	s := testFakeSettings(t, "echo $$ > '"+t.TempDir()+"/unused'; while :; do sleep 1; done")
	marker := filepath.Join(s.ConfigDir, "pid-test")
	script := "#!/bin/sh\necho $$ > '" + marker + "'\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(s.CorePath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := coreRunner.SpeedTest(ctx, s, nil, "direct"); done <- err }()
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, e := os.Stat(marker); e == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("no temporary process")
		}
		time.Sleep(10 * time.Millisecond)
	}
	b, e := os.ReadFile(marker)
	if e != nil {
		t.Fatal(e)
	}
	pid, e := strconv.Atoi(strings.TrimSpace(string(b)))
	if e != nil {
		t.Fatal(e)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("cancellation did not finish")
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatal("temporary core left running")
	}
	entries, e := os.ReadDir(tmp)
	if e != nil || len(entries) != 0 {
		t.Fatalf("temporary data not removed: %v %v", entries, e)
	}
}
func TestSpeedRealCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" {
		t.Skip("real core not configured")
	}
	s := DefaultSettings()
	s.CorePath = core
	s.ConfigDir = t.TempDir()
	s.Inbounds = []ManagedInbound{}
	result, err := coreRunner.SpeedTest(context.Background(), s, nil, "direct")
	if err != nil || result["ok"] != true {
		t.Fatalf("speed test: %v %v", result, err)
	}
	t.Logf("download bytes: %v; Mbps: %v", result["downloadBytes"], result["downloadMbps"])
}

func TestSpeedEndpointRejectsUnwantedTargetsAndSharesLimiter(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	p := Profile{Type: "vless", Name: "test", VLESS: &VLESSOptions{Server: "example.com", Port: 443, UUID: auditUUID, Security: "tls", Network: "tcp"}}
	if err := a.store.UpsertProfile(&p); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "direct", "block", "group:g", "unknown"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/speed-test", strings.NewReader(fmt.Sprintf(`{"target":%q}`, v)))
		a.speedTestProfile(w, r)
		if w.Code != 400 {
			t.Fatalf("%q: %d", v, w.Code)
		}
	}
	if ok, _ := a.testLimit.start(time.Now()); !ok {
		t.Fatal("lock unavailable")
	}
	defer a.testLimit.finish(time.Now())
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/speed-test", strings.NewReader(fmt.Sprintf(`{"target":%q}`, p.ID)))
	a.speedTestProfile(w, r)
	if w.Code != 429 {
		t.Fatalf("shared limiter: %d", w.Code)
	}
}

func TestSpeedProbeReturnsPartialOnTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(speedTestBytes, 10))
		w.WriteHeader(200)
		_, _ = w.Write(make([]byte, 300000))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port := speedMockSOCKS(t, u.Host)
	status, n, d, err := socksDownloadProbe(context.Background(), port, srv.URL, 300*time.Millisecond, nil, "u", "p")
	if err != nil || status != 200 || n != 300000 || d <= 0 {
		t.Fatalf("partial result %d %d %s %v", status, n, d, err)
	}
}
