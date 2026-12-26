package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestTUNIncludedInPrivateRuntimeStats(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "tun-test", Type: "tun", Enabled: true, InterfaceName: "tun0", Address: "172.31.255.1/30", MTU: 1500, Stack: "gvisor", Target: "direct"}}
	p, d, _, err := writeStatsRuntimeConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Experimental struct {
			V2Ray struct {
				Stats struct {
					Inbounds []string `json:"inbounds"`
				} `json:"stats"`
			} `json:"v2ray_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Experimental.V2Ray.Stats.Inbounds) != 1 || v.Experimental.V2Ray.Stats.Inbounds[0] != "tun-test" {
		t.Fatalf("unexpected tags %#v", v)
	}
}
