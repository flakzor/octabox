package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpeedParallelCapAndConcurrency(t *testing.T) {
	var calls atomic.Int32
	ready := make(chan struct{})
	code, n, d, e := speedDownloadParallel(context.Background(), time.Second, func(context.Context) (int, int64, error) {
		if calls.Add(1) == speedTestStreams {
			close(ready)
		}
		<-ready
		return 200, speedStreamBytes, nil
	})
	if e != nil || code != 200 || n != 500000000 || calls.Load() != speedTestStreams || d <= 0 {
		t.Fatal(code, n, d, calls.Load(), e)
	}
}
func TestSpeedParallelDeadline(t *testing.T) {
	_, n, d, e := speedDownloadParallel(context.Background(), 50*time.Millisecond, func(ctx context.Context) (int, int64, error) { <-ctx.Done(); return 200, 300000, ctx.Err() })
	if e != nil || n != 3000000 || d < 40*time.Millisecond || d > time.Second {
		t.Fatal(n, d, e)
	}
}
func TestSpeedParallelCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	_, n, _, e := speedDownloadParallel(ctx, time.Second, func(ctx context.Context) (int, int64, error) {
		if calls.Add(1) == speedTestStreams {
			cancel()
		}
		<-ctx.Done()
		return 200, 300000, ctx.Err()
	})
	if !errors.Is(e, context.Canceled) || n != 3000000 {
		t.Fatal(n, e)
	}
}
func TestSpeedParallelFailureStopsPeers(t *testing.T) {
	var calls atomic.Int32
	_, _, _, e := speedDownloadParallel(context.Background(), time.Second, func(ctx context.Context) (int, int64, error) {
		if calls.Add(1) == 1 {
			return 403, 0, fmt.Errorf("HTTP 403")
		}
		<-ctx.Done()
		return 0, 0, ctx.Err()
	})
	if e == nil || e.Error() != "HTTP 403" {
		t.Fatal(e)
	}
}
func TestSpeedParallelShortAndOverflow(t *testing.T) {
	for _, n := range []int64{1, speedStreamBytes + 1} {
		_, _, _, e := speedDownloadParallel(context.Background(), time.Second, func(context.Context) (int, int64, error) { return 200, n, nil })
		if e == nil {
			t.Fatal("accepted", n)
		}
	}
}
