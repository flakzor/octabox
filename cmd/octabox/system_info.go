package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// System snapshot for the status page: host memory/CPU from /proc plus
// cgroup limits when the panel runs inside an LXC container (there /proc
// still shows the host, so the container figures come from cgroup files).
type systemInfo struct {
	MemTotalBytes     int64   `json:"memTotal"`
	MemAvailableBytes int64   `json:"memAvailable"`
	Load1             float64 `json:"load1"`
	Load5             float64 `json:"load5"`
	Load15            float64 `json:"load15"`
	Cores             int     `json:"cores"`
	CPUPercent        float64 `json:"cpuPercent"` // -1 until a second sample exists
	CgroupMemMax      int64   `json:"cgroupMemMax,omitempty"`
	CgroupMemCurrent  int64   `json:"cgroupMemCurrent,omitempty"`
}

var cpuSample struct {
	sync.Mutex
	total uint64
	idle  uint64
	at    time.Time
}

func readSystemInfo() systemInfo {
	info := systemInfo{CPUPercent: -1, Cores: runtime.NumCPU()}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		info.MemTotalBytes, info.MemAvailableBytes = parseMeminfo(string(data))
	}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		info.Load1, info.Load5, info.Load15 = parseLoadavg(string(data))
	}
	if data, err := os.ReadFile("/proc/stat"); err == nil {
		info.CPUPercent = sampleCPUPercent(string(data))
	}
	info.CgroupMemMax, info.CgroupMemCurrent = readCgroupMemory()
	return info
}

func parseMeminfo(s string) (total, available int64) {
	var free, buffers, cached int64
	for _, line := range strings.Split(s, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = v * 1024
		case "MemAvailable:":
			available = v * 1024
		case "MemFree:":
			free = v * 1024
		case "Buffers:":
			buffers = v * 1024
		case "Cached:":
			cached = v * 1024
		}
	}
	if available == 0 {
		available = free + buffers + cached
	}
	return
}

func parseLoadavg(s string) (l1, l5, l15 float64) {
	f := strings.Fields(s)
	if len(f) >= 3 {
		l1, _ = strconv.ParseFloat(f[0], 64)
		l5, _ = strconv.ParseFloat(f[1], 64)
		l15, _ = strconv.ParseFloat(f[2], 64)
	}
	return
}

func parseProcStatCPU(s string) (total, idle uint64, ok bool) {
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 5 {
			return 0, 0, false
		}
		vals := make([]uint64, 0, len(f)-1)
		for _, p := range f[1:] {
			v, err := strconv.ParseUint(p, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals = append(vals, v)
		}
		for _, v := range vals {
			total += v
		}
		idle = vals[3] // idle
		if len(vals) > 4 {
			idle += vals[4] // iowait
		}
		return total, idle, true
	}
	return 0, 0, false
}

func cpuPercentBetween(prevTotal, prevIdle, total, idle uint64) float64 {
	dt := float64(total) - float64(prevTotal)
	di := float64(idle) - float64(prevIdle)
	if dt <= 0 || di < 0 {
		return -1
	}
	p := 100 * (1 - di/dt)
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return p
}

func sampleCPUPercent(stat string) float64 {
	total, idle, ok := parseProcStatCPU(stat)
	if !ok {
		return -1
	}
	cpuSample.Lock()
	defer cpuSample.Unlock()
	prevTotal, prevIdle, prevAt := cpuSample.total, cpuSample.idle, cpuSample.at
	cpuSample.total, cpuSample.idle, cpuSample.at = total, idle, time.Now()
	// No staleness cutoff: after a long gap (status tab inactive, browser
	// throttling timers) the delta is a smoothed average over the gap, but
	// still the same quantity the UI bar renders. Returning -1 here made
	// the UI fall back to load average, where text and bar disagreed.
	if prevAt.IsZero() || total <= prevTotal {
		return -1
	}
	return cpuPercentBetween(prevTotal, prevIdle, total, idle)
}

func readCgroupMemory() (maxBytes, currentBytes int64) {
	// cgroup v2 (modern LXC / Proxmox guests).
	if data, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if s := strings.TrimSpace(string(data)); s != "max" {
			maxBytes, _ = strconv.ParseInt(s, 10, 64)
		}
		if data, err := os.ReadFile("/sys/fs/cgroup/memory.current"); err == nil {
			currentBytes, _ = strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
		}
		if maxBytes > 0 {
			return
		}
	}
	// cgroup v1 fallback; unlimited limits report a near-2^63 sentinel.
	if data, err := os.ReadFile("/sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil && v > 0 && v < (1<<62) {
			maxBytes = v
		}
	}
	if data, err := os.ReadFile("/sys/fs/cgroup/memory/memory.usage_in_bytes"); err == nil {
		currentBytes, _ = strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	}
	return
}
