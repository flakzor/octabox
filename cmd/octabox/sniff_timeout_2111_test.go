package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSniffTimeoutPerInbound(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{
		{ID: "a", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 10001, Target: "direct", Sniff: true, SniffTimeout: "1s"},
		{ID: "b", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 10002, Target: "direct", Sniff: false, SniffTimeout: "2s"},
		{ID: "c", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 10003, Target: "direct", Sniff: true},
	}
	cfg, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg["route"].(map[string]interface{})["rules"].([]interface{})
	var sniff []map[string]interface{}
	for _, r := range rules {
		v := r.(map[string]interface{})
		if v["action"] == "sniff" {
			sniff = append(sniff, v)
		}
	}
	if len(sniff) != 2 || sniff[0]["timeout"] != "1s" {
		t.Fatalf("bad rules %v", sniff)
	}
	if _, exists := sniff[1]["timeout"]; exists {
		t.Fatal("default timeout must be omitted")
	}
	b, _ := json.Marshal(s)
	var saved Settings
	if err = json.Unmarshal(b, &saved); err != nil || saved.Inbounds[0].SniffTimeout != "1s" {
		t.Fatalf("roundtrip %s %v", b, err)
	}
	s.Inbounds[0].SniffTimeout = "999s"
	if _, err = buildConfig(s, nil); err == nil || !strings.Contains(err.Error(), "сниффера") {
		t.Fatalf("expected validation: %v", err)
	}
}
func TestSniffTimeoutTun(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "t", Type: "tun", Enabled: true, InterfaceName: "tun0", Address: "172.31.250.1/30", MTU: 1500, Stack: "gvisor", Target: "direct", SniffTimeout: "1s"}}
	cfg, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg["route"].(map[string]interface{})["rules"].([]interface{})
	if rules[0].(map[string]interface{})["timeout"] != "1s" {
		t.Fatal(rules)
	}
}
