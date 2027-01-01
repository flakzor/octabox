package main

import (
	"net"
	"os"
	"testing"
)

func TestTunFirewallAddress(t *testing.T) {
	for _, tc := range []struct {
		in, want, peer string
		ok             bool
	}{
		{"172.31.255.1/30", "172.31.255.1", "172.31.255.2", true},
		{"fd00::1/126,172.31.255.1/30", "172.31.255.1", "172.31.255.2", true},
		{"172.31.255.1/32", "", "", false}, {"fd00::1/126", "", "", false}, {"bad", "", "", false},
	} {
		a, b, e := tunFirewallAddress(ManagedInbound{Address: tc.in})
		if (e == nil) != tc.ok || a != tc.want || b != tc.peer {
			t.Fatalf("%q: %q %q %v", tc.in, a, b, e)
		}
	}
}
func TestTunPortMustBelongToProcess(t *testing.T) {
	l, e := net.Listen("tcp4", "127.7.6.5:0")
	if e != nil {
		t.Skip(e)
	}
	defer l.Close()
	p, e := tunOwnedPort("/proc", os.Getpid(), "127.7.6.5")
	if e != nil || p != l.Addr().(*net.TCPAddr).Port {
		t.Fatalf("listener %d %v", p, e)
	}
	if _, e = tunOwnedPort("/proc", os.Getpid(), "127.7.6.4"); e == nil {
		t.Fatal("accepted unowned listener")
	}
}
func TestParseFirewallDump(t *testing.T) {
	dump := "-P INPUT ACCEPT\n-P FORWARD ACCEPT\n-N OCTABOX_TUN_INPUT\n-A INPUT -j OCTABOX_TUN_INPUT\n-A OCTABOX_TUN_INPUT -i tun0 -s 172.31.255.2/32 -d 172.31.255.1/32 -p tcp -m tcp --dport 12345 -j ACCEPT\n-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT\n"
	exists, jump, rules := parseFirewallDump(dump)
	if !exists {
		t.Fatal("chain not detected")
	}
	if !jump {
		t.Fatal("INPUT jump not detected")
	}
	key := tunFirewallRuleKey(tunFirewallTarget{name: "tun0", ip: "172.31.255.1", peer: "172.31.255.2", port: 12345})
	if !rules[key] {
		t.Fatalf("rule %q missing from %v", key, rules)
	}
	if len(rules) != 1 {
		t.Fatalf("unexpected rules %v", rules)
	}
	exists, jump, rules = parseFirewallDump("")
	if exists || jump || len(rules) != 0 {
		t.Fatal("empty dump reported state")
	}
}
func TestFirewallAutomaticForKeeneticSystemMixed(t *testing.T) {
	old := distribution
	defer func() { distribution = old }()
	distribution = "keenetic"
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "t", Type: "tun", Enabled: true, InterfaceName: "tun0", Address: "172.31.255.1/30", Stack: "system", Target: "direct"}}
	for _, stack := range []string{"system", "mixed"} {
		s.Inbounds[0].Stack = stack
		for _, legacy := range []bool{false, true} {
			s.Inbounds[0].TunFirewall = legacy
			if !tunFirewallEnabled(s) {
				t.Fatalf("%s legacy=%v not enabled", stack, legacy)
			}
		}
	}
	s.Inbounds[0].Stack = "gvisor"
	if tunFirewallEnabled(s) {
		t.Fatal("gvisor needs no rule")
	}
	s.Inbounds[0].Stack = "system"
	s.Inbounds[0].Enabled = false
	if tunFirewallEnabled(s) {
		t.Fatal("disabled TUN")
	}
	s.Inbounds[0].Enabled = true
	distribution = "ubuntu"
	if tunFirewallEnabled(s) {
		t.Fatal("ubuntu forbidden")
	}
}
