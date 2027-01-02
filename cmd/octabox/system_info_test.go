package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSystemInfoEndpoint(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/system", nil)
	(&App{}).systemInfo(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if w.Body.Len() == 0 {
		t.Fatal("empty body")
	}
}

func TestParseMeminfo(t *testing.T) {
	sample := "MemTotal:       16384000 kB\nMemFree:         1024000 kB\nMemAvailable:    8192000 kB\nBuffers:           512000 kB\nCached:          2048000 kB\n"
	total, avail := parseMeminfo(sample)
	if total != 16384000*1024 {
		t.Fatalf("total %d", total)
	}
	if avail != 8192000*1024 {
		t.Fatalf("available %d", avail)
	}
	legacy := "MemTotal:       4096000 kB\nMemFree:         1024000 kB\nBuffers:           512000 kB\nCached:          2048000 kB\n"
	total, avail = parseMeminfo(legacy)
	if total != 4096000*1024 {
		t.Fatalf("legacy total %d", total)
	}
	if avail != (1024000+512000+2048000)*1024 {
		t.Fatalf("legacy available %d", avail)
	}
}

func TestParseLoadavg(t *testing.T) {
	l1, l5, l15 := parseLoadavg("0.42 0.35 0.30 2/123 4567\n")
	if l1 != 0.42 || l5 != 0.35 || l15 != 0.30 {
		t.Fatalf("load %v %v %v", l1, l5, l15)
	}
}

func TestCPUPercentBetween(t *testing.T) {
	// 1000 ticks pass, 750 of them idle -> 25% busy.
	if got := cpuPercentBetween(10000, 8000, 11000, 8750); got != 25 {
		t.Fatalf("percent %v want 25", got)
	}
	if got := cpuPercentBetween(11000, 8750, 11000, 8750); got != -1 {
		t.Fatalf("no delta %v want -1", got)
	}
	total, idle, ok := parseProcStatCPU("cpu  100 0 100 800 50 0 0 0 0 0\ncpu0 50 0 50 400 25 0 0 0 0 0\n")
	if !ok || total != 1050 || idle != 850 {
		t.Fatalf("stat total=%d idle=%d ok=%v", total, idle, ok)
	}
}

func TestSampleCPUPercentAfterLongGap(t *testing.T) {
	// Cold start has no previous sample -> -1 (UI load fallback), but a
	// previous sample from long ago (status tab inactive, throttled
	// timers) must still produce a percent averaged over the gap instead
	// of -1: the fallback showed load average in the text while the bar
	// rendered load/cores as a percent, so the two disagreed.
	reset := func() {
		cpuSample.Lock()
		cpuSample.total, cpuSample.idle, cpuSample.at = 0, 0, time.Time{}
		cpuSample.Unlock()
	}
	reset()
	defer reset()
	first := "cpu  100 0 100 750 50 0 0 0 0 0\n" // total 1000, idle 800
	if got := sampleCPUPercent(first); got != -1 {
		t.Fatalf("cold sample percent %v want -1", got)
	}
	cpuSample.Lock()
	cpuSample.at = time.Now().Add(-time.Hour)
	cpuSample.Unlock()
	// Delta over the gap: 1000 ticks pass, 750 idle -> 25% busy.
	second := "cpu  250 0 200 1450 100 0 0 0 0 0\n" // total 2000, idle 1550
	if got := sampleCPUPercent(second); got != 25 {
		t.Fatalf("percent after long gap %v want 25", got)
	}
}

func TestReadSystemInfoSmoke(t *testing.T) {
	info := readSystemInfo()
	if info.Cores <= 0 {
		t.Fatal("cores not detected")
	}
	// /proc exists on the Linux CI runners; values must be sane when present.
	if info.MemTotalBytes < 0 || info.MemAvailableBytes < 0 {
		t.Fatal("negative memory values")
	}
	if info.CgroupMemMax < 0 || info.CgroupMemCurrent < 0 {
		t.Fatal("negative cgroup values")
	}
}
