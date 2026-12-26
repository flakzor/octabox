package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// writeStatsRuntimeConfig never changes the persistent configuration and
// places both configuration and socket in a fresh owner-only directory.
func writeStatsRuntimeConfig(settings Settings, profiles []Profile) (path, dir, socket string, err error) {
	var tags []string
	for _, in := range effectiveInbounds(settings) {
		if in.Enabled && (in.Type == "socks" || in.Type == "tun") {
			tags = append(tags, strings.TrimSpace(in.ID))
		}
	}
	if len(tags) == 0 {
		return "", "", "", fmt.Errorf("no supported inbounds")
	}
	config, err := buildConfig(settings, profiles)
	if err != nil {
		return "", "", "", err
	}
	dir, err = os.MkdirTemp("", "octas-")
	if err != nil {
		return "", "", "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(dir)
		}
	}()
	socket = filepath.Join(dir, "s")
	// Linux AF_UNIX paths are at most 107 bytes.
	if len(socket) > 100 {
		return "", dir, "", fmt.Errorf("socket path too long")
	}
	exp, ok := config["experimental"].(map[string]interface{})
	if !ok {
		exp = map[string]interface{}{}
		config["experimental"] = exp
	}
	exp["v2ray_api"] = map[string]interface{}{"listen": "unix:" + socket, "stats": map[string]interface{}{"enabled": true, "inbounds": tags}}
	data, err := json.Marshal(config)
	if err != nil {
		return "", dir, "", err
	}
	path = filepath.Join(dir, "config.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		return "", dir, "", err
	}
	success = true
	return path, dir, socket, nil
}

// socksCounters holds the core's v2ray_api inbound counters. up is uplink:
// bytes the connected devices sent into the inbound. down is downlink: bytes
// delivered from the inbound to the devices. The panel shows down as принято
// and up as отдано, matching what the user's device received and sent.
type socksCounters struct{ up, down uint64 }

// readSocksStats only queries a private Unix socket. It never resets counters.
// Empty stat list is valid: the core creates counters lazily on first connection.
func readSocksStats(path string, tags map[string]bool) (map[string]socksCounters, error) {
	if path == "" {
		return nil, fmt.Errorf("statistics unavailable")
	}
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 750 * time.Millisecond}
	resp, err := client.Get("http://unix/stats")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("statistics HTTP %d", resp.StatusCode)
	}
	// One megabyte is well above normal inbound counts, but prevents unbounded reads.
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("statistics response too large")
	}
	var raw struct {
		Version int `json:"version"`
		Stat    []struct {
			Name  string `json:"name"`
			Value int64  `json:"value"`
		} `json:"stat"`
	}
	if len(data) == 0 || data[0] != '{' {
		return nil, fmt.Errorf("invalid statistics response")
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw.Version != 1 {
		return nil, fmt.Errorf("unsupported statistics protocol")
	}
	result := make(map[string]socksCounters, len(tags))
	for tag := range tags {
		result[tag] = socksCounters{}
	}
	// Match exact full names, not a prefix or split susceptible to crafted IDs.
	names := make(map[string]struct {
		tag    string
		uplink bool
	}, 2*len(tags))
	for tag := range tags {
		names["inbound>>>"+tag+">>>traffic>>>uplink"] = struct {
			tag    string
			uplink bool
		}{tag, true}
		names["inbound>>>"+tag+">>>traffic>>>downlink"] = struct {
			tag    string
			uplink bool
		}{tag, false}
	}
	seen := make(map[string]bool)
	for _, v := range raw.Stat {
		n, ok := names[v.Name]
		if !ok {
			continue
		}
		if v.Value < 0 || seen[v.Name] {
			return nil, fmt.Errorf("invalid statistics counter")
		}
		seen[v.Name] = true
		c := result[n.tag]
		if n.uplink {
			c.up = uint64(v.Value)
		} else {
			c.down = uint64(v.Value)
		}
		result[n.tag] = c
	}
	return result, nil
}

// Only the custom build advertises this private protocol. A generic core with
// V2Ray gRPC may parse the config but does not support unix: HTTP snapshots.
func supportsLocalStats(settings Settings) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, settings.CorePath, "version")
	cmd.WaitDelay = 500 * time.Millisecond
	applyCoreEnvironment(cmd)
	data, err := cmd.Output()
	if err != nil {
		return false
	}
	line := strings.SplitN(string(data), "\n", 2)[0]
	return strings.Contains(line, "-localstats-")
}
