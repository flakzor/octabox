package main

// Keenetic only: optional, narrowly scoped INPUT access for sing-tun's
// system TCP listener. This does not manage FORWARD, NAT or routing.
import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const tunFirewallChain = "OCTABOX_TUN_INPUT"

type tunFirewallTarget struct {
	name, ip, peer string
	port           int
}

func tunFirewallEnabled(s Settings) bool {
	if isUbuntu() {
		return false
	}
	for _, in := range effectiveInbounds(s) {
		if in.Enabled && in.Type == "tun" && (in.Stack == "system" || in.Stack == "mixed") {
			return true
		}
	}
	return false
}
func tunFirewallAddress(in ManagedInbound) (string, string, error) {
	for _, raw := range strings.FieldsFunc(in.Address, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' }) {
		p, e := netip.ParsePrefix(raw)
		if e != nil {
			return "", "", e
		}
		a := p.Addr()
		if !a.Is4() {
			continue
		}
		n := a.Next()
		if !n.IsValid() || !p.Contains(n) {
			return "", "", fmt.Errorf("TUN requires a next IPv4 address")
		}
		return a.String(), n.String(), nil
	}
	return "", "", fmt.Errorf("TUN firewall requires an IPv4 prefix")
}

// Detect only listeners actually held by this PID and bound to this TUN IP.
func tunOwnedPort(proc string, pid int, addr string) (int, error) {
	entries, err := os.ReadDir(filepath.Join(proc, strconv.Itoa(pid), "fd"))
	if err != nil {
		return 0, err
	}
	owned := map[string]bool{}
	for _, e := range entries {
		v, err := os.Readlink(filepath.Join(proc, strconv.Itoa(pid), "fd", e.Name()))
		if err == nil && strings.HasPrefix(v, "socket:[") && strings.HasSuffix(v, "]") {
			owned[strings.TrimSuffix(strings.TrimPrefix(v, "socket:["), "]")] = true
		}
	}
	f, err := os.Open(filepath.Join(proc, strconv.Itoa(pid), "net/tcp"))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	ip := net.ParseIP(addr).To4()
	if ip == nil {
		return 0, fmt.Errorf("invalid IPv4")
	}
	var ports []int
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		v := strings.Fields(scanner.Text())
		if len(v) < 10 || v[3] != "0A" || !owned[v[9]] {
			continue
		}
		parts := strings.Split(v[1], ":")
		if len(parts) != 2 {
			continue
		}
		raw, err := hex.DecodeString(parts[0])
		if err != nil || len(raw) != 4 || raw[3] != ip[0] || raw[2] != ip[1] || raw[1] != ip[2] || raw[0] != ip[3] {
			continue
		}
		n, err := strconv.ParseUint(parts[1], 16, 16)
		if err == nil && n > 0 {
			ports = append(ports, int(n))
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	if len(ports) != 1 {
		return 0, fmt.Errorf("TUN listener: expected one owned port for %s, found %d", addr, len(ports))
	}
	return ports[0], nil
}
func firewallCommand(args ...string) error {
	_, err := firewallCapture(args...)
	return err
}

// firewallCapture runs one iptables command and returns its output. When the
// xtables lock is held by another program (exit code 4) the command is retried
// for up to a second; a longer-held lock is reported instead of lost.
func firewallCapture(args ...string) (string, error) {
	deadline := time.Now().Add(time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		out, err := exec.CommandContext(ctx, "iptables", args...).CombinedOutput()
		cancel()
		if err == nil {
			return string(out), nil
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 4 && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
			continue
		}
		return string(out), fmt.Errorf("iptables %v: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
}
func fw(args ...string) error { return firewallCommand(append([]string{"-t", "filter"}, args...)...) }
func clearTunFirewall() error {
	// Never remove arbitrary rules. The name is reserved by this application.
	for i := 0; i < 8; i++ {
		if fw("-C", "INPUT", "-j", tunFirewallChain) != nil {
			break
		}
		if err := fw("-D", "INPUT", "-j", tunFirewallChain); err != nil {
			return err
		}
	}
	if fw("-L", tunFirewallChain, "-n") != nil {
		return nil
	}
	if err := fw("-F", tunFirewallChain); err != nil {
		return err
	}
	return fw("-X", tunFirewallChain)
}
func tunFirewallRuleKey(t tunFirewallTarget) string {
	return t.name + "|" + t.peer + "/32|" + t.ip + "/32|" + strconv.Itoa(t.port)
}
func firewallRuleKey(fields []string) (string, bool) {
	var iface, src, dst, port string
	for i := 0; i+1 < len(fields); i++ {
		switch fields[i] {
		case "-i":
			iface = fields[i+1]
		case "-s":
			src = fields[i+1]
		case "-d":
			dst = fields[i+1]
		case "--dport":
			port = fields[i+1]
		}
	}
	if iface == "" || src == "" || dst == "" || port == "" {
		return "", false
	}
	return iface + "|" + src + "|" + dst + "|" + port, true
}
func hasJumpTarget(fields []string, chain string) bool {
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "-j" && fields[i+1] == chain {
			return true
		}
	}
	return false
}

// parseFirewallDump reads one `iptables -S` dump: our chain's existence, the
// INPUT jump to it, and the rule keys already present in the chain.
func parseFirewallDump(out string) (chainExists, inputJump bool, rules map[string]bool) {
	rules = map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch {
		case f[0] == "-N" && f[1] == tunFirewallChain:
			chainExists = true
		case f[0] == "-A" && len(f) >= 3 && f[1] == "INPUT" && hasJumpTarget(f, tunFirewallChain):
			inputJump = true
		case f[0] == "-A" && len(f) >= 3 && f[1] == tunFirewallChain:
			if key, ok := firewallRuleKey(f); ok {
				rules[key] = true
			}
		}
	}
	return
}
func installTunFirewall(targets []tunFirewallTarget) error {
	// One dump per pass instead of a probe process per rule: steady state
	// costs a single iptables invocation.
	out, err := firewallCapture("-t", "filter", "-S")
	if err != nil {
		return err
	}
	chainExists, inputJump, existing := parseFirewallDump(out)
	if !chainExists {
		if err := fw("-N", tunFirewallChain); err != nil {
			return err
		}
	}
	// Missing rules are added independently; live flows stay undisturbed.
	for _, t := range targets {
		if existing[tunFirewallRuleKey(t)] {
			continue
		}
		args := []string{"-i", t.name, "-s", t.peer + "/32", "-d", t.ip + "/32", "-p", "tcp", "--dport", strconv.Itoa(t.port), "-j", "ACCEPT"}
		if err := fw(append([]string{"-A", tunFirewallChain}, args...)...); err != nil {
			return err
		}
	}
	if !inputJump {
		if err := fw("-I", "INPUT", "1", "-j", tunFirewallChain); err != nil {
			return err
		}
	}
	return nil
}
func monitorTunFirewall(settings Settings, pid int, stop <-chan struct{}, done chan<- struct{}, status func(string)) {
	defer close(done)
	defer func() {
		if err := clearTunFirewall(); err != nil {
			log.Printf("TUN firewall cleanup: %v", err)
		}
	}()
	// Clear stale application-owned rules from any previous abnormal shutdown.
	if err := clearTunFirewall(); err != nil {
		log.Printf("TUN firewall initial cleanup: %v", err)
	}
	// 10s cadence with a single dump per pass keeps fork/exec pressure on
	// weak routers negligible; the first pass runs immediately above.
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	last := ""
	lastTargets := ""
	status("waiting")
	for {
		var targets []tunFirewallTarget
		var why string
		for _, in := range effectiveInbounds(settings) {
			if !in.Enabled || in.Type != "tun" || (in.Stack != "system" && in.Stack != "mixed") {
				continue
			}
			a, b, err := tunFirewallAddress(in)
			if err != nil {
				why = err.Error()
				break
			}
			port, err := tunOwnedPort("/proc", pid, a)
			if err != nil {
				why = err.Error()
				break
			}
			targets = append(targets, tunFirewallTarget{in.InterfaceName, a, b, port})
		}
		if why == "" && len(targets) > 0 {
			key := fmt.Sprint(targets)
			if lastTargets != "" && lastTargets != key {
				if err := clearTunFirewall(); err != nil {
					why = err.Error()
				}
			}
			if why == "" {
				lastTargets = key
			}
			if why == "" {
				if err := installTunFirewall(targets); err != nil {
					why = err.Error()
				}
			}
		}
		if why != "" && lastTargets != "" {
			if err := clearTunFirewall(); err != nil {
				log.Printf("TUN firewall cleanup after error: %v", err)
			} else {
				lastTargets = ""
			}
		}
		if why != "" {
			status("error")
		} else if len(targets) > 0 {
			status("active")
		}
		if why != last {
			if why != "" {
				log.Printf("TUN firewall not ready: %s", why)
			} else {
				log.Printf("TUN firewall: scoped INPUT rules active")
			}
			last = why
		}
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}
