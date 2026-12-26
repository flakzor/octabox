package main

import (
	"net"
	"os"
	"os/exec"
	"testing"
)

func TestGuardLinkNetNS(t *testing.T) {
	if os.Getenv("SBX_GUARD_NETNS_TEST") != "1" {
		t.Skip("requires disposable network namespace")
	}
	self, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.Readlink("/proc/1/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	if self == init || os.Geteuid() != 0 {
		t.Fatal("refusing to modify host network")
	}
	if out, err := exec.Command("ip", "tuntap", "add", "dev", "sbxguard0", "mode", "tun").CombinedOutput(); err != nil {
		t.Fatalf("tun: %v %s", err, out)
	}
	defer exec.Command("ip", "link", "del", "sbxguard0").Run()
	in, err := net.InterfaceByName("sbxguard0")
	if err != nil {
		t.Fatal(err)
	}
	if err = tunGuardLinkChange("not-the-name", in.Index, true); err == nil {
		t.Fatal("accepted wrong name")
	}
	if err = tunGuardLinkChange(in.Name, in.Index, true); err != nil {
		t.Fatal(err)
	}
	in, err = net.InterfaceByName("sbxguard0")
	if err != nil || in.Flags&net.FlagUp == 0 {
		t.Fatal("not up", in, err)
	}
	if err = tunGuardLinkChange(in.Name, in.Index, false); err != nil {
		t.Fatal(err)
	}
	in, err = net.InterfaceByName("sbxguard0")
	if err != nil || in.Flags&net.FlagUp != 0 {
		t.Fatal("not down", in, err)
	}
	if err = tunGuardLinkChange(in.Name, in.Index, true); err != nil {
		t.Fatal(err)
	}
}
