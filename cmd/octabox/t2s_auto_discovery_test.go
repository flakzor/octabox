package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestT2SDiscoveryParse(t *testing.T) {
	config := "tunnel:\n  name: t2s0\n  ipv4: 172.20.12.1\nsocks5:\n  port: 10800\n  address: 127.0.0.1\n  username: secret\n  password: secret\nmisc:\n  log-id: Proxy0\n"
	got, err := t2sParseDiscoveryConfig(strings.NewReader(config))
	if err != nil || got.Name != "t2s0" || got.Port != 10800 || !got.Address.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("parse %#v %v", got, err)
	}
	for _, bad := range []string{config + "socks5:\n  port: 100\n", strings.Replace(config, "name: t2s0", "name: eth0", 1), strings.Replace(config, "127.0.0.1", "proxy.example", 1), strings.Replace(config, "port: 10800", "port: -1", 1)} {
		if _, err = t2sParseDiscoveryConfig(strings.NewReader(bad)); err == nil {
			t.Fatal("bad config accepted")
		}
	}
}
func TestT2SDiscoveryMatchAddressAndPort(t *testing.T) {
	in := ManagedInbound{Type: "socks", Listen: "192.168.1.1", Port: 10800}
	a := t2sDiscoveredEndpoint{Name: "t2s0", Address: net.ParseIP("192.168.1.1"), Port: 10800}
	b := t2sDiscoveredEndpoint{Name: "t2s1", Address: net.ParseIP("192.168.2.1"), Port: 10800}
	name, e := t2sUniqueEndpoint(in, []t2sDiscoveredEndpoint{a, b}, nil)
	if e != nil || name != "t2s0" {
		t.Fatalf("%q %v", name, e)
	}
	in.Listen = "0.0.0.0"
	if _, e = t2sUniqueEndpoint(in, []t2sDiscoveredEndpoint{a, b}, []net.IP{a.Address, b.Address}); e == nil {
		t.Fatal("ambiguous interfaces accepted")
	}
	if _, e = t2sUniqueEndpoint(in, []t2sDiscoveredEndpoint{a}, nil); e == nil {
		t.Fatal("non-local endpoint accepted for wildcard")
	}
	in.Listen = "::"
	if _, e = t2sUniqueEndpoint(in, []t2sDiscoveredEndpoint{a}, []net.IP{a.Address}); e == nil {
		t.Fatal("IPv6 wildcard assumed dual-stack")
	}
}
func TestT2SDiscoveryFilesAndProcess(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	run := filepath.Join(root, "run")
	if e := os.MkdirAll(filepath.Join(proc, "42"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(run, 0700); e != nil {
		t.Fatal(e)
	}
	config := []byte("tunnel:\n  name: t2s0\nsocks5:\n  port: 10800\n  address: 127.0.0.1\n  password: do-not-print\n")
	if e := os.WriteFile(filepath.Join(run, "proxy-cfg-t2s0"), config, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := []byte("/usr/bin/hev-socks5-tunnel\x00/var/run/proxy-cfg-t2s0\x00")
	if e := os.WriteFile(filepath.Join(proc, "42", "cmdline"), cmd, 0600); e != nil {
		t.Fatal(e)
	}
	live, e := t2sLiveConfigs(proc)
	if e != nil || !live["proxy-cfg-t2s0"] {
		t.Fatalf("live %#v %v", live, e)
	}
	in := ManagedInbound{Type: "socks", Listen: "127.0.0.1", Port: 10800}
	name, e := t2sDiscoverFromDir(in, run, live, nil)
	if e != nil || name != "t2s0" {
		t.Fatalf("discovery %q %v", name, e)
	}
	if e = os.Chmod(filepath.Join(run, "proxy-cfg-t2s0"), 0666); e != nil {
		t.Fatal(e)
	}
	if _, e = t2sDiscoverFromDir(in, run, live, nil); e == nil {
		t.Fatal("accepted writable proxy config")
	}
	if _, e = t2sDiscoverFromDir(in, run, map[string]bool{}, nil); e == nil {
		t.Fatal("accepted no live process")
	}
}

func TestT2SDiscoveryTwoClientsSamePortDifferentAddresses(t *testing.T) {
	dir := t.TempDir()
	clients := []struct{ name, address string }{{"t2s0", "127.0.0.1"}, {"t2s1", "192.168.1.1"}}
	live := map[string]bool{}
	for _, v := range clients {
		name := "proxy-cfg-" + v.name
		conf := fmt.Sprintf("tunnel:\n  name: %s\nsocks5:\n  port: 10800\n  address: %s\n", v.name, v.address)
		if e := os.WriteFile(filepath.Join(dir, name), []byte(conf), 0600); e != nil {
			t.Fatal(e)
		}
		live[name] = true
	}
	for _, v := range clients {
		in := ManagedInbound{Type: "socks", Listen: v.address, Port: 10800}
		got, e := t2sDiscoverFromDir(in, dir, live, nil)
		if e != nil || got != v.name {
			t.Fatalf("listen %s got %q: %v", v.address, got, e)
		}
	}
	in := ManagedInbound{Type: "socks", Listen: "0.0.0.0", Port: 10800}
	_, err := t2sDiscoverFromDir(in, dir, live, []net.IP{net.ParseIP("192.168.1.1")})
	if err == nil {
		t.Fatal("ambiguous wildcard accepted")
	}
}
