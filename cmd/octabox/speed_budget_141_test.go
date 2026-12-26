package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpeedBudgetMatrix(t *testing.T) {
	for _, streams := range []int{1, 5, 10} {
		for _, budget := range []int64{100000000, 300000000, 500000000} {
			t.Run(fmt.Sprintf("%d-%d", streams, budget), func(t *testing.T) {
				var calls, active, max atomic.Int32
				var amounts atomic.Int64
				ready := make(chan struct{})
				code, n, _, err := speedDownloadBudget(context.Background(), 2*time.Second, streams, budget, func(ctx context.Context, amount int64) (int, int64, error) {
					calls.Add(1)
					if amount <= 0 || amount > speedStreamBytes {
						t.Error(amount)
					}
					amounts.Add(amount)
					a := active.Add(1)
					for {
						m := max.Load()
						if a <= m || max.CompareAndSwap(m, a) {
							break
						}
					}
					if a == int32(streams) {
						select {
						case <-ready:
						default:
							close(ready)
						}
					}
					select {
					case <-ready:
					case <-ctx.Done():
						return 0, 0, ctx.Err()
					}
					active.Add(-1)
					return 200, amount, nil
				})
				if err != nil || code != 200 || n != budget || amounts.Load() != budget || max.Load() != int32(streams) {
					t.Fatal(code, n, amounts.Load(), max.Load(), calls.Load(), err)
				}
			})
		}
	}
}
func TestSpeedBudgetCancelDeadlineAndInvalid(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, _, _, e := speedDownloadBudget(ctx, time.Second, 1, 100000000, func(ctx context.Context, _ int64) (int, int64, error) { cancel(); return 200, 300000, context.Canceled })
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	_, n, _, e := speedDownloadBudget(context.Background(), 50*time.Millisecond, 1, 100000000, func(ctx context.Context, _ int64) (int, int64, error) { <-ctx.Done(); return 200, 300000, ctx.Err() })
	if e != nil || n != 300000 {
		t.Fatal(n, e)
	}
	for _, tc := range []struct {
		s int
		b int64
	}{{8, 100000000}, {1, 99999999}, {100, 500000000}} {
		_, _, _, e := speedDownloadBudget(context.Background(), time.Second, tc.s, tc.b, func(context.Context, int64) (int, int64, error) { t.Error("should not run"); return 0, 0, nil })
		if e == nil {
			t.Fatal(tc)
		}
	}
}
func TestSpeedBudgetRealCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" || os.Getenv("SPEED_BUDGET_REAL") != "1" {
		t.Skip("real budget test not enabled")
	}
	for _, streams := range []int{1, 5, 10} {
		t.Run(fmt.Sprint(streams), func(t *testing.T) {
			s := DefaultSettings()
			s.CorePath = core
			s.ConfigDir = t.TempDir()
			s.Inbounds = []ManagedInbound{}
			r, e := coreRunner.SpeedTestWithBudget(context.Background(), s, nil, "direct", "truefilesize", streams, 100000000)
			if e != nil || r["ok"] != true || r["downloadBytes"] != int64(100000000) {
				t.Fatalf("status=%v error=%v bytes=%v err=%v", r["httpCode"], r["error"], r["downloadBytes"], e)
			}
			t.Logf("streams %d bytes %v Mbps %v", streams, r["downloadBytes"], r["downloadMbps"])
		})
	}
}
func TestSpeedBudgetRealServers(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" || os.Getenv("SPEED_SERVERS_REAL") != "1" {
		t.Skip("real server tests not enabled")
	}
	for _, id := range []string{"libre-ams", "libre-lon", "libre-fra", "libre-prg", "libre-beg", "truefilesize"} {
		t.Run(id, func(t *testing.T) {
			s := DefaultSettings()
			s.CorePath = core
			s.ConfigDir = t.TempDir()
			s.Inbounds = []ManagedInbound{}
			r, e := coreRunner.SpeedTestWithBudget(context.Background(), s, nil, "direct", id, 5, 100000000)
			if e != nil || r["ok"] != true || r["downloadBytes"] != int64(100000000) {
				t.Fatalf("status=%v error=%v bytes=%v err=%v", r["httpCode"], r["error"], r["downloadBytes"], e)
			}
			t.Logf("%s bytes=%v Mbps=%v", id, r["downloadBytes"], r["downloadMbps"])
		})
	}
}
