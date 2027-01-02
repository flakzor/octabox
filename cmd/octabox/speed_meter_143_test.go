package main

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestSpeedPeakIntervals(t *testing.T) {
	base := time.Now()
	s := speedPeakSampler{at: base}
	s.sample(base.Add(500*time.Millisecond), 999999, time.Second)
	if s.samples != 0 {
		t.Fatal("partial interval recorded")
	}
	s.sample(base.Add(time.Second), 1000000, time.Second)
	if s.samples != 1 || s.peak != 8 {
		t.Fatal(s)
	}
	s.sample(base.Add(2*time.Second), 3500000, time.Second)
	if s.samples != 2 || s.peak != 20 {
		t.Fatal(s)
	}
	s.sample(base.Add(2500*time.Millisecond), 9000000, time.Second)
	if s.samples != 2 || s.peak != 20 {
		t.Fatal(s)
	}
	s.sample(base.Add(3*time.Second), 3500000, time.Second)
	if s.samples != 2 {
		t.Fatal("empty interval counted", s)
	}
}
func TestSpeedMeterShortTest(t *testing.T) {
	_, stop := startSpeedMeter(context.Background(), time.Second)
	peak, ok := stop()
	if ok || peak != 0 {
		t.Fatal(peak, ok)
	}
}
func TestSpeedMeterConcurrent(t *testing.T) {
	// Sampling happens on the meter goroutine's 50ms ticker; under -race
	// load a single short sleep can elapse before that goroutine runs.
	// Retry with a fresh meter instead of failing on scheduling luck.
	for attempt := 0; attempt < 50; attempt++ {
		ctx, stop := startSpeedMeter(context.Background(), 50*time.Millisecond)
		c := ctx.Value(speedCounterKey{}).(*speedByteCounter)
		_, _ = c.Write(make([]byte, 10000))
		time.Sleep(120 * time.Millisecond)
		peak, ok := stop()
		if ok && peak > 0 && !math.IsNaN(peak) {
			return
		}
	}
	t.Fatal("speed meter never sampled")
}
func TestSpeedMeterCountsSOCKSDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "200000")
		_, _ = w.Write(make([]byte, 100000))
		w.(http.Flusher).Flush()
		time.Sleep(1200 * time.Millisecond)
		_, _ = w.Write(make([]byte, 100000))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port := speedMockSOCKS(t, u.Host)
	ctx, stop := startSpeedMeter(context.Background(), time.Second)
	status, n, _, err := socksDownloadOptions(ctx, port, srv.URL, 3*time.Second, nil, "u", "p", 200000, false, false)
	peak, ok := stop()
	if err != nil || n != 200000 || status != 200 || !ok || peak < 0.6 || peak > 1.0 {
		t.Fatal(status, n, peak, ok, err)
	}
}
func TestSpeedMeterRealCore(t *testing.T) {
	core := os.Getenv("SINGBOX_TEST_CORE")
	if core == "" || os.Getenv("SPEED_METER_REAL") != "1" {
		t.Skip("real meter test not enabled")
	}
	s := DefaultSettings()
	s.CorePath = core
	s.ConfigDir = t.TempDir()
	s.Inbounds = []ManagedInbound{}
	r, e := coreRunner.SpeedTestWithBudget(context.Background(), s, nil, "direct", "truefilesize", 5, 500000000)
	if e != nil || r["ok"] != true {
		t.Fatalf("status=%v error=%v bytes=%v err=%v", r["httpCode"], r["error"], r["downloadBytes"], e)
	}
	p, ok := r["peakMbps"].(float64)
	if ok && (p <= 0 || math.IsInf(p, 0) || math.IsNaN(p)) {
		t.Fatal("invalid peak", p)
	}
	t.Logf("bytes=%v seconds=%v average=%v peak=%v present=%v", r["downloadBytes"], r["downloadSeconds"], r["downloadMbps"], p, ok)
}
