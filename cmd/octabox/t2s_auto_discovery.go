package main

// Read-only discovery primitives for the optional Keenetic auto mode.
// This parser intentionally ignores credentials and rejects ambiguous or
// unsupported syntax instead of guessing which network interface to control.
import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type t2sDiscoveredEndpoint struct {
	Name    string
	Address net.IP
	Port    int
}

func t2sDiscoveryScalar(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) == 0 {
		return "", fmt.Errorf("empty scalar")
	}
	if strings.HasPrefix(s, "\"") {
		v, e := strconv.Unquote(s)
		if e != nil {
			return "", e
		}
		return v, nil
	}
	if strings.HasPrefix(s, "'") {
		if len(s) < 2 || s[len(s)-1] != '\'' {
			return "", fmt.Errorf("bad quoted scalar")
		}
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	if strings.ContainsAny(s, "#{}[],\t \r\n") {
		return "", fmt.Errorf("unsupported scalar")
	}
	return s, nil
}

func t2sParseDiscoveryConfig(r io.Reader) (t2sDiscoveredEndpoint, error) {
	var out t2sDiscoveredEndpoint
	scan := bufio.NewScanner(io.LimitReader(r, 65537))
	scan.Buffer(make([]byte, 4096), 65537)
	section := ""
	seen := map[string]bool{}
	total := 0
	for scan.Scan() {
		line := strings.TrimSuffix(scan.Text(), "\r")
		total += len(line) + 1
		if total > 65536 {
			return out, fmt.Errorf("config too large")
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			if strings.HasSuffix(trimmed, ":") {
				section = strings.TrimSuffix(trimmed, ":")
			} else {
				section = ""
			}
			continue
		}
		var key string
		if section == "tunnel" && strings.HasPrefix(trimmed, "name:") {
			key = "name"
		}
		if section == "socks5" && strings.HasPrefix(trimmed, "address:") {
			key = "address"
		}
		if section == "socks5" && strings.HasPrefix(trimmed, "port:") {
			key = "port"
		}
		if key == "" {
			continue
		}
		if seen[key] {
			return out, fmt.Errorf("duplicate %s", key)
		}
		seen[key] = true
		value, err := t2sDiscoveryScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, key+":")))
		if err != nil {
			return out, fmt.Errorf("invalid %s", key)
		}
		switch key {
		case "name":
			out.Name = value
		case "address":
			out.Address = net.ParseIP(value)
		case "port":
			out.Port, err = strconv.Atoi(value)
			if err != nil {
				return out, fmt.Errorf("invalid port")
			}
		}
	}
	if err := scan.Err(); err != nil {
		return out, err
	}
	if !t2sGuardName.MatchString(out.Name) || len(out.Name) > 15 || out.Address == nil || out.Port < 1 || out.Port > 65535 {
		return out, fmt.Errorf("incomplete or unsupported endpoint")
	}
	return out, nil
}

// Match only a provably local IP; hostnames and ambiguous binds are rejected.
// The list returned by the caller must enumerate current local IP addresses.
func t2sEndpointMatches(in ManagedInbound, e t2sDiscoveredEndpoint, local []net.IP) bool {
	if in.Type != "socks" || in.Port != e.Port || e.Address == nil || e.Address.IsUnspecified() {
		return false
	}
	listenText := strings.TrimSpace(in.Listen)
	if listenText == "" {
		listenText = "0.0.0.0"
	}
	listen := net.ParseIP(listenText)
	if listen == nil {
		return false
	}
	if listen.Equal(e.Address) {
		return true
	}
	if !listen.IsUnspecified() {
		return false
	}
	// IPv6 wildcard dual-stack semantics depend on IPV6_V6ONLY: do not infer it.
	if listen.To4() == nil || e.Address.To4() == nil {
		return false
	}
	if e.Address.IsLoopback() {
		return true
	}
	for _, ip := range local {
		if ip.Equal(e.Address) {
			return true
		}
	}
	return false
}

// Multiple distinct matching interfaces are ambiguous and must be surfaced.
func t2sUniqueEndpoint(in ManagedInbound, candidates []t2sDiscoveredEndpoint, local []net.IP) (string, error) {
	name := ""
	for _, e := range candidates {
		if !t2sEndpointMatches(in, e, local) {
			continue
		}
		if name != "" {
			return "", fmt.Errorf("multiple matching proxy clients")
		}
		name = e.Name
	}
	if name == "" {
		return "", fmt.Errorf("no matching proxy client")
	}
	return name, nil
}

func t2sAutoBindingKey(in ManagedInbound) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", in.ID, in.Listen, in.Port)))
	return fmt.Sprintf("%x", h)
}

// The journal can restore an automatically disabled interface even if NDMS
// removed its runtime config while it is DOWN. Old/manual records have no key.
func (m *tunMonitor) t2sAutoNameLocked(in ManagedInbound) (string, error) {
	j, err := t2sJournalRead(m.app.store.dir)
	if err != nil {
		return "", err
	}
	boot, err := t2sBootID()
	if err != nil {
		return "", err
	}
	for _, r := range j.Records {
		if r.InboundID == in.ID {
			if r.BootID != boot || r.AutoKey == "" || r.AutoKey != t2sAutoBindingKey(in) {
				return "", fmt.Errorf("journal binding mismatch")
			}
			iface, e := net.InterfaceByIndex(r.Index)
			if e != nil || iface.Name != r.Name {
				return "", fmt.Errorf("interface identity changed")
			}
			return r.Name, nil
		}
	}
	if m.discover == nil {
		return "", fmt.Errorf("discovery unavailable")
	}
	return m.discover(in)
}

// An automatically managed target must be referenced by a running native
// hev-socks5-tunnel process, not merely a stale file with the right name.
func t2sLiveConfigs(procDir string) (map[string]bool, error) {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, e := strconv.Atoi(entry.Name()); e != nil {
			continue
		}
		f, e := os.Open(filepath.Join(procDir, entry.Name(), "cmdline"))
		if e != nil {
			continue
		}
		b, e := io.ReadAll(io.LimitReader(f, 16385))
		f.Close()
		if e != nil || len(b) > 16384 {
			continue
		}
		args := strings.Split(string(b), "\x00")
		if len(args) < 2 || filepath.Base(args[0]) != "hev-socks5-tunnel" {
			continue
		}
		for _, arg := range args[1:] {
			if strings.HasPrefix(arg, "/var/run/proxy-cfg-t2s") || strings.HasPrefix(arg, "/run/proxy-cfg-t2s") {
				out[filepath.Base(arg)] = true
			}
		}
	}
	return out, nil
}
func t2sDiscoverFromDir(in ManagedInbound, dir string, live map[string]bool, local []net.IP) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	candidates := []t2sDiscoveredEndpoint{}
	for _, entry := range entries {
		const prefix = "proxy-cfg-"
		file := entry.Name()
		if !strings.HasPrefix(file, prefix) {
			continue
		}
		suffix := strings.TrimPrefix(file, prefix)
		if !t2sGuardName.MatchString(suffix) || len(suffix) > 15 || !live[file] {
			continue
		}
		path := filepath.Join(dir, file)
		st, e := os.Lstat(path)
		if e != nil {
			return "", fmt.Errorf("cannot inspect proxy config")
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 || sys.Uid != uint32(os.Geteuid()) {
			return "", fmt.Errorf("unsafe proxy config permissions")
		}
		f, e := os.Open(path)
		if e != nil {
			return "", fmt.Errorf("cannot read proxy config")
		}
		ep, e := t2sParseDiscoveryConfig(f)
		f.Close()
		if e != nil || ep.Name != suffix {
			return "", fmt.Errorf("invalid proxy config")
		}
		candidates = append(candidates, ep)
	}
	return t2sUniqueEndpoint(in, candidates, local)
}
func t2sDiscoverKeenetic(in ManagedInbound) (string, error) {
	live, err := t2sLiveConfigs("/proc")
	if err != nil {
		return "", err
	}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	local := []net.IP{}
	for _, a := range addresses {
		ip, _, e := net.ParseCIDR(a.String())
		if e == nil {
			local = append(local, ip)
		}
	}
	return t2sDiscoverFromDir(in, "/var/run", live, local)
}
