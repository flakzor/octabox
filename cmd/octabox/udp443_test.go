package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBlockUDP443PerInbound(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "tun-yt", Type: "tun", Enabled: true, InterfaceName: "tunyt", Address: "172.30.1.1/30", Stack: "system", Target: "direct", BlockUDP443: true}, {ID: "tun-other", Type: "tun", Enabled: true, InterfaceName: "tunother", Address: "172.30.2.1/30", Stack: "system", Target: "direct"}, {ID: "socks", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Target: "direct"}}
	cfg, e := buildConfig(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	rs := cfg["route"].(map[string]interface{})["rules"].([]interface{})
	if len(rs) != 6 {
		t.Fatalf("unexpected rules: %+v", rs)
	}
	r := rs[0].(map[string]interface{})
	if r["action"] != "reject" || r["method"] != "default" || r["network"] != "udp" || r["port"] != 443 || r["inbound"].([]string)[0] != "tun-yt" {
		t.Fatalf("incorrect reject %+v", r)
	}
	if rs[1].(map[string]interface{})["action"] != "sniff" || rs[2].(map[string]interface{})["action"] != "route" {
		t.Fatal("reject must precede sniff and route")
	}
	for _, v := range rs[1:] {
		r := v.(map[string]interface{})
		if r["action"] == "reject" {
			t.Fatalf("unexpected reject %+v", r)
		}
	}
	b, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var saved Settings
	if e = json.Unmarshal(b, &saved); e != nil || !saved.Inbounds[0].BlockUDP443 || saved.Inbounds[1].BlockUDP443 {
		t.Fatalf("roundtrip %+v %v", saved.Inbounds, e)
	}
	if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
		data, _ := json.Marshal(cfg)
		p := filepath.Join(t.TempDir(), "config.json")
		if e = os.WriteFile(p, data, 0600); e != nil {
			t.Fatal(e)
		}
		out, e := exec.Command(core, "check", "-c", p).CombinedOutput()
		if e != nil {
			t.Fatalf("core check %v: %s", e, out)
		}
	}
	s.Inbounds[0].BlockUDP443 = false
	cfg, e = buildConfig(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	rs = cfg["route"].(map[string]interface{})["rules"].([]interface{})
	for _, v := range rs {
		if v.(map[string]interface{})["action"] == "reject" {
			t.Fatal("disabled option blocked traffic")
		}
	}
	s.Inbounds[2].BlockUDP443 = true
	if _, e = buildConfig(s, nil); e == nil {
		t.Fatal("option must not apply to SOCKS")
	}
}
