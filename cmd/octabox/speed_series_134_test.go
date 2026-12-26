package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSpeedSeriesCap(t *testing.T) {
	calls := 0
	code, n, d, err := speedDownloadSeries(context.Background(), 100000000, time.Second, func(ctx context.Context) (int, int64, error) { calls++; return 200, speedTestBytes, nil })
	if err != nil || code != 200 || n != 100000000 || calls != 20 || d <= 0 {
		t.Fatalf("%d %d %s %d %v", code, n, d, calls, err)
	}
}
func TestSpeedSeriesTimeLimitPartial(t *testing.T) {
	calls := 0
	_, n, d, err := speedDownloadSeries(context.Background(), 100000000, 50*time.Millisecond, func(ctx context.Context) (int, int64, error) {
		calls++
		if calls == 1 {
			return 200, speedTestBytes, nil
		}
		<-ctx.Done()
		return 200, 300000, ctx.Err()
	})
	if err != nil || n != 5300000 || calls != 2 || d < 40*time.Millisecond {
		t.Fatalf("n=%d calls=%d d=%s err=%v", n, calls, d, err)
	}
}
func TestSpeedSeriesCancelAndErrors(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		_, n, _, err := speedDownloadSeries(ctx, 100000000, time.Second, func(context.Context) (int, int64, error) { cancel(); return 200, 300000, context.Canceled })
		if n != 300000 || !errors.Is(err, context.Canceled) {
			t.Fatal(n, err)
		}
	})
	t.Run("failure", func(t *testing.T) {
		calls := 0
		_, n, _, err := speedDownloadSeries(context.Background(), 100000000, time.Second, func(context.Context) (int, int64, error) {
			calls++
			if calls == 1 {
				return 200, speedTestBytes, nil
			}
			return 403, 0, fmt.Errorf("HTTP 403")
		})
		if n != speedTestBytes || err == nil {
			t.Fatal(n, err)
		}
	})
	t.Run("bad-count", func(t *testing.T) {
		_, _, _, err := speedDownloadSeries(context.Background(), 100000000, time.Second, func(context.Context) (int, int64, error) { return 200, speedTestBytes + 1, nil })
		if err == nil {
			t.Fatal("oversized chunk accepted")
		}
	})
}
