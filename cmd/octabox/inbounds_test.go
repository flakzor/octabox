package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMultipleInboundsAndCore(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{
		{ID: "tun-one", Type: "tun", Enabled: true, InterfaceName: "tun0", Address: "172.30.1.1/30", MTU: 1500, Stack: "system", Target: "direct"},
		{ID: "tun-two", Type: "tun", Enabled: true, InterfaceName: "tun1", Address: "172.30.2.1/30", MTU: 1400, Stack: "gvisor", Target: "block"},
		{ID: "socks-one", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Username: "user", Password: "secret", Target: "direct"},
		{ID: "socks-two", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1081, Target: "block"},
	}
	cfg, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	ins := cfg["inbounds"].([]interface{})
	if len(ins) != 4 {
		t.Fatalf("got %d", len(ins))
	}
	sock := ins[2].(map[string]interface{})
	if len(sock["users"].([]interface{})) != 1 {
		t.Fatal("missing users")
	}
	rules := cfg["route"].(map[string]interface{})["rules"].([]interface{})
	if len(rules) != 6 {
		t.Fatalf("rules %v", rules)
	}
	if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
		data, _ := json.Marshal(cfg)
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, data, 0600)
		out, err := exec.Command(core, "check", "-c", path).CombinedOutput()
		if err != nil {
			t.Fatalf("check: %v %s", err, out)
		}
	}
	s.Inbounds[0].AutoRoute = true
	s.Inbounds[1].AutoRoute = true
	if _, err = buildConfig(s, nil); err == nil {
		t.Fatal("conflicting auto_route accepted")
	}
	s.Inbounds[1].AutoRoute = false
	s.Inbounds[2].Password = ""
	if _, err = buildConfig(s, nil); err == nil {
		t.Fatal("partial credentials accepted")
	}
}
func TestLegacyInboundsMigration(t *testing.T) {
	s := DefaultSettings()
	if len(effectiveInbounds(s)) != 2 {
		t.Fatal("legacy migration")
	}
	s.Inbounds = []ManagedInbound{}
	if len(effectiveInbounds(s)) != 0 {
		t.Fatal("empty array must not restore legacy")
	}
}

func TestExistingLegacyAutoRoutePreserved(t *testing.T) {
	s := DefaultSettings()
	if err := json.Unmarshal([]byte(`{"tun":{"enabled":true,"interfaceName":"sbtun0","address":"172.31.250.1/30","autoRoute":true,"autoRedirect":true}}`), &s); err != nil {
		t.Fatal(err)
	}
	entries := effectiveInbounds(s)
	if len(entries) != 2 || !entries[1].AutoRoute || !entries[1].AutoRedirect || entries[1].InterfaceName != "sbtun0" {
		t.Fatalf("legacy settings lost: %+v", entries)
	}
}
