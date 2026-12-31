package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
