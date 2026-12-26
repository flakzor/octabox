package main

import (
	"strings"
	"testing"
)

func groupFixture() (Settings, []Profile) {
	s := DefaultSettings()
	p := []Profile{{ID: "a", Name: "a", Enabled: true, Type: "vless", VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 12345, UUID: "00000000-0000-4000-8000-000000000001", Network: "tcp", Security: "none"}}, {ID: "b", Name: "b", Enabled: true, Type: "vless", VLESS: &VLESSOptions{Server: "127.0.0.1", Port: 12346, UUID: "00000000-0000-4000-8000-000000000001", Network: "tcp", Security: "none"}}}
	s.Groups = []FallbackGroup{{ID: "g1", Name: "Test", Profiles: []string{"a", "b"}, BlacklistTimeout: "5s"}}
	s.Inbounds = []ManagedInbound{{ID: "in", Name: "in", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Target: "group:g1"}}
	return s, p
}
func TestFallbackConfig(t *testing.T) {
	s, p := groupFixture()
	c, e := buildConfig(s, p)
	if e != nil {
		t.Fatal(e)
	}
	outs := c["outbounds"].([]interface{})
	var group map[string]interface{}
	seen := map[string]bool{}
	for _, x := range outs {
		o := x.(map[string]interface{})
		seen[o["tag"].(string)] = true
		if o["type"] == "fallback" {
			group = o
		}
	}
	if group == nil || !seen["profile-a"] || !seen["profile-b"] {
		t.Fatal(outs)
	}
	tags := group["outbounds"].([]string)
	if strings.Join(tags, ",") != "profile-a,profile-b" || group["blacklist_timeout"] != "5s" {
		t.Fatal(group)
	}
	r := c["route"].(map[string]interface{})["rules"].([]interface{})[0].(map[string]interface{})
	if r["outbound"] != "fallback-g1" {
		t.Fatal(r)
	}
}
func TestFallbackValidation(t *testing.T) {
	s, p := groupFixture()
	if e := validateGroups(s, p); e != nil {
		t.Fatal(e)
	}
	s.Groups[0].Profiles = []string{"a", "a"}
	if validateGroups(s, p) == nil {
		t.Fatal("duplicate accepted")
	}
	s.Groups[0].Profiles = []string{"a", "missing"}
	if validateGroups(s, p) == nil {
		t.Fatal("missing accepted")
	}
	s.Groups[0].Profiles = []string{"a", "b"}
	p[1].Enabled = false
	if validateGroups(s, p) == nil {
		t.Fatal("disabled accepted")
	}
	p[1].Enabled = true
	s.Groups[0].BlacklistTimeout = "0s"
	if validateGroups(s, p) == nil {
		t.Fatal("zero accepted")
	}
}
func TestFallbackDependencies(t *testing.T) {
	s, p := groupFixture()
	if len(profileDependents(s, "a", false)) == 0 {
		t.Fatal("missing group dependency")
	}
	store := NewStore(t.TempDir())
	store.Settings = s
	store.Profiles = p
	if err := store.DeleteProfile("a"); err == nil {
		t.Fatal("group member deletion allowed")
	}
}
