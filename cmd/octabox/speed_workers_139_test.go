package main

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpeedWorkersLimits(t *testing.T) {
	for _, n := range []int{5, 8, 10} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			var calls, active, max atomic.Int32
			ready := make(chan struct{})
			code, bytes, _, err := speedDownloadWorkers(context.Background(), 2*time.Second, n, func(context.Context) (int, int64, error) {
				k := calls.Add(1)
				a := active.Add(1)
				for {
					old := max.Load()
					if a <= old || max.CompareAndSwap(old, a) {
						break
					}
				}
				if k == int32(n) {
					close(ready)
				}
				<-ready
				active.Add(-1)
				return 200, speedStreamBytes, nil
			})
			if err != nil || code != 200 || bytes != 500000000 || calls.Load() != 10 || max.Load() != int32(n) {
				t.Fatal(code, bytes, calls.Load(), max.Load(), err)
			}
		})
	}
}
func TestSpeedWorkersDeadlineCancelError(t *testing.T) {
	for _, n := range []int{5, 8, 10} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			_, bytes, _, err := speedDownloadWorkers(context.Background(), 50*time.Millisecond, n, func(ctx context.Context) (int, int64, error) { <-ctx.Done(); return 200, 300000, ctx.Err() })
			if err != nil || bytes != int64(n)*300000 {
				t.Fatal(bytes, err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			var calls atomic.Int32
			_, _, _, err = speedDownloadWorkers(ctx, time.Second, n, func(ctx context.Context) (int, int64, error) {
				if calls.Add(1) == int32(n) {
					cancel()
				}
				<-ctx.Done()
				return 200, 1, ctx.Err()
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			_, _, _, err = speedDownloadWorkers(context.Background(), time.Second, n, func(ctx context.Context) (int, int64, error) { return 429, 0, fmt.Errorf("HTTP 429") })
			if err == nil {
				t.Fatal("missing error")
			}
		})
	}
}
func TestSpeedWorkersRejectInvalid(t *testing.T) {
	for _, n := range []int{-1, 1, 6, 100} {
		_, _, _, err := speedDownloadWorkers(context.Background(), time.Second, n, func(context.Context) (int, int64, error) { t.Error("probe called"); return 0, 0, nil })
		if err == nil {
			t.Fatal(n)
		}
		a := &App{store: NewStore(t.TempDir())}
		w := httptest.NewRecorder()
		a.speedTestProfile(w, httptest.NewRequest("POST", "/api/speed-test", strings.NewReader(fmt.Sprintf(`{"target":"x","streams":%d}`, n))))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}

func TestSpeedWorkersRealCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" || os.Getenv("SPEED_WORKERS_REAL") != "1" {
		t.Skip("real worker test not enabled")
	}
	for _, n := range []int{5, 10} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := DefaultSettings()
			s.CorePath = core
			s.ConfigDir = t.TempDir()
			s.Inbounds = []ManagedInbound{}
			r, e := coreRunner.SpeedTestWithStreams(context.Background(), s, nil, "direct", "truefilesize", n)
			if e != nil || r["ok"] != true {
				t.Fatalf("status=%v error=%v bytes=%v err=%v", r["httpCode"], r["error"], r["downloadBytes"], e)
			}
			t.Logf("streams=%d bytes=%v Mbps=%v", n, r["downloadBytes"], r["downloadMbps"])
		})
	}
}
