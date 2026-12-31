package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type inboundObservation struct {
	MonitorStatus string `json:"monitorStatus,omitempty"`
	// Traffic directions are named from the connected device's point of view:
	// Download is what the device received through this inbound (the core's
	// downlink), Upload is what the device sent into it (the core's uplink).
	// Verified against the real core: downloading through a SOCKS inbound grows
	// only the downlink counter, uploading grows only the uplink counter.
	Download      uint64 `json:"downloadBytes,omitempty"`
	Upload        uint64 `json:"uploadBytes,omitempty"`
	Known         bool   `json:"trafficKnown"`
	CountersKnown bool   `json:"countersKnown"`
	TunAttached   bool   `json:"tunAttached"`
	FirewallState string `json:"firewallState,omitempty"`
	ClientNAT     string `json:"clientNat,omitempty"`
	Traffic       bool   `json:"traffic"`
	Interface     bool   `json:"interfacePresent"`
	Listening     bool   `json:"listening"`
	SocketKnown   bool   `json:"socketKnown"`
	Active        bool   `json:"active"`
}

var trafficSamples = struct {
	sync.Mutex
	values map[string]tunSample
}{values: map[string]tunSample{}}

type tunSample struct {
	rx, tx uint64
	at     time.Time
}

// An iff entry on a TUN fd is evidence that this process holds a TUN with
// the same name. Lack of iff, access denial, older kernels and namespace
// differences are all unknown, not negative proof. The kernel may allow an
// interface to be moved across namespaces; names alone are not absolute proof.
func tunFDNames(proc string, pid int) map[string]bool {
	result := map[string]bool{}
	if pid <= 0 {
		return result
	}
	base := filepath.Join(proc, strconv.Itoa(pid))
	ours, e1 := os.Stat(filepath.Join(proc, "self/ns/net"))
	theirs, e2 := os.Stat(filepath.Join(base, "ns/net"))
	if e1 != nil || e2 != nil || !os.SameFile(ours, theirs) {
		return result
	}
	entries, err := os.ReadDir(filepath.Join(base, "fd"))
	if err != nil {
		return result
	}
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		target, err := os.Readlink(filepath.Join(base, "fd", entry.Name()))
		if err != nil || target != "/dev/net/tun" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(base, "fdinfo", entry.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			k, v, found := strings.Cut(line, ":")
			if found && k == "iff" {
				name := strings.TrimSpace(v)
				if name != "" {
					result[name] = true
				}
			}
		}
	}
	return result
}

// Serialize collection as well as sample updates, so concurrent browser polls
// cannot apply an older snapshot after a newer one.
var inboundStatusMu sync.Mutex
var socksSamples = map[string]struct {
	up, down uint64
	at       time.Time
}{}

func ownedListeningPorts(pid int) (map[int]bool, bool) {
	entries, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	if err != nil {
		return nil, false
	}
	sockets := map[string]bool{}
	for _, e := range entries {
		l, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, e.Name()))
		if err == nil && strings.HasPrefix(l, "socket:[") && strings.HasSuffix(l, "]") {
			sockets[strings.TrimSuffix(strings.TrimPrefix(l, "socket:["), "]")] = true
		}
	}
	ports := map[int]bool{}
	available := false
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		available = true
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 10 || fields[3] != "0A" || !sockets[fields[9]] {
				continue
			}
			parts := strings.Split(fields[1], ":")
			if len(parts) != 2 {
				continue
			}
			n, err := strconv.ParseUint(parts[1], 16, 16)
			if err == nil {
				ports[int(n)] = true
			}
		}
	}
	return ports, available
}
func interfaceTraffic(name string) (uint64, uint64, bool) {
	if name == "" || filepath.Base(name) != name {
		return 0, 0, false
	}
	if _, err := net.InterfaceByName(name); err != nil {
		return 0, 0, false
	}
	read := func(k string) (uint64, error) {
		b, e := os.ReadFile(filepath.Join("/sys/class/net", name, "statistics", k))
		if e != nil {
			return 0, e
		}
		return strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	}
	rx, e1 := read("rx_bytes")
	tx, e2 := read("tx_bytes")
	return rx, tx, e1 == nil && e2 == nil
}
func (a *App) inboundStatus(w http.ResponseWriter, r *http.Request) {
	inboundStatusMu.Lock()
	defer inboundStatusMu.Unlock()
	settings := a.store.settingsSnapshot()
	running, pid, startedAt, _ := coreRunner.Running()
	active, _ := coreRunner.activeSnapshot()
	activeByID := map[string]ManagedInbound{}
	if running {
		for _, in := range effectiveInbounds(active) {
			activeByID[in.ID] = in
		}
	}
	ports, known := map[int]bool{}, false
	if running {
		ports, known = ownedListeningPorts(pid)
	}
	result := map[string]inboundObservation{}
	tunNames := map[string]bool{}
	if running {
		tunNames = tunFDNames("/proc", pid)
	}
	tags := map[string]bool{}
	for _, in := range activeByID {
		if in.Enabled && (in.Type == "socks" || in.Type == "tun") {
			tags[strings.TrimSpace(in.ID)] = true
		}
	}
	var sockStats map[string]socksCounters
	var statsErr error
	if running && len(tags) > 0 {
		sockStats, statsErr = readSocksStats(coreRunner.statsSocket(pid, startedAt), tags)
		stillRunning, currentPID, currentStart, _ := coreRunner.Running()
		if !stillRunning || currentPID != pid || !currentStart.Equal(startedAt) {
			statsErr = fmt.Errorf("core changed while reading statistics")
		}
	} else {
		statsErr = fmt.Errorf("statistics unavailable")
	}
	if statsErr != nil {
		socksSamples = map[string]struct {
			up, down uint64
			at       time.Time
		}{}
	}
	trafficSamples.Lock()
	defer trafficSamples.Unlock()
	monitors := a.tunMonitor.statuses()
	for _, in := range effectiveInbounds(settings) {
		v := inboundObservation{MonitorStatus: monitors[in.ID]}
		actual, exists := activeByID[in.ID]
		v.Active = running && exists && actual.Enabled
		if v.Active && actual.Type == "tun" {
			iface, err := net.InterfaceByName(actual.InterfaceName)
			v.Interface = err == nil
			v.TunAttached = v.Interface && tunNames[actual.InterfaceName]
			if (actual.Stack == "system" || actual.Stack == "mixed") && !isUbuntu() {
				coreRunner.mu.Lock()
				v.FirewallState = coreRunner.firewallState
				coreRunner.mu.Unlock()
			}
			// Client-address preservation covers only the TUN interfaces it manages.
			for _, name := range clientNATInterfaces(settings) {
				if name == actual.InterfaceName {
					coreRunner.mu.Lock()
					v.ClientNAT = coreRunner.natState
					coreRunner.mu.Unlock()
					break
				}
			}
			if statsErr == nil {
				if c, ok := sockStats[strings.TrimSpace(actual.ID)]; ok {
					v.Download, v.Upload, v.CountersKnown = c.down, c.up, true
				}
			}
			if v.Interface {
				rx, tx, ok := interfaceTraffic(actual.InterfaceName)
				key := fmt.Sprintf("%d:%d:%s:%s:%d", pid, startedAt.UnixNano(), in.ID, actual.InterfaceName, iface.Index)
				old, seen := trafficSamples.values[key]
				if ok {
					now := time.Now()
					v.Known = seen && now.Sub(old.at) <= 20*time.Second && rx >= old.rx && tx >= old.tx
					v.Traffic = v.Known && (rx > old.rx || tx > old.tx)
					trafficSamples.values[key] = tunSample{rx, tx, now}
				} else {
					delete(trafficSamples.values, key)
				}
			}
		}
		if v.Active && actual.Type == "socks" {
			v.SocketKnown = known
			v.Listening = ports[actual.Port]
			if statsErr == nil {
				c, ok := sockStats[strings.TrimSpace(actual.ID)]
				if ok {
					key := fmt.Sprintf("%d:%d:%s", pid, startedAt.UnixNano(), actual.ID)
					old, seen := socksSamples[key]
					now := time.Now()
					v.Download, v.Upload, v.CountersKnown = c.down, c.up, true
					v.Known = seen && now.Sub(old.at) <= 20*time.Second && c.up >= old.up && c.down >= old.down
					v.Traffic = v.Known && (c.up > old.up || c.down > old.down)
					socksSamples[key] = struct {
						up, down uint64
						at       time.Time
					}{c.up, c.down, now}
				}
			}
		}
		result[in.ID] = v
	}
	// Bound memory if settings change frequently.
	if len(socksSamples) > 2048 {
		socksSamples = map[string]struct {
			up, down uint64
			at       time.Time
		}{}
	}
	if len(trafficSamples.values) > 2048 {
		trafficSamples.values = map[string]tunSample{}
	}
	writeJSON(w, 200, result)
}
