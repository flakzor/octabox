package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestURLTestOptions1121(t *testing.T) {
	s, p := groupFixture()
	s.Groups[0].Type = "urltest"
	s.Groups[0].BlacklistTimeout = ""
	cfg, err := buildConfig(s, p)
	if err != nil {
		t.Fatal(err)
	}
	group := func(c map[string]interface{}) map[string]interface{} {
		for _, x := range c["outbounds"].([]interface{}) {
			m := x.(map[string]interface{})
			if m["tag"] == "fallback-g1" {
				return m
			}
		}
		t.Fatal("group missing")
		return nil
	}
	d := group(cfg)
	for _, k := range []string{"tolerance", "idle_timeout", "interrupt_exist_connections"} {
		if _, ok := d[k]; ok {
			t.Fatalf("default must not emit %s", k)
		}
	}
	s.Groups[0].Interval = "5m"
	s.Groups[0].Tolerance = 125
	s.Groups[0].IdleTimeout = "1h"
	s.Groups[0].InterruptExistConnections = true
	if err = validateGroups(s, p); err != nil {
		t.Fatal(err)
	}
	cfg, err = buildConfig(s, p)
	if err != nil {
		t.Fatal(err)
	}
	d = group(cfg)
	if d["tolerance"] != uint16(125) || d["idle_timeout"] != "1h" || d["interrupt_exist_connections"] != true {
		t.Fatal(d)
	}
	b, _ := json.Marshal(s)
	var round Settings
	if err = json.Unmarshal(b, &round); err != nil || !reflect.DeepEqual(s.Groups, round.Groups) {
		t.Fatal(err, round.Groups)
	}
	for _, test := range []struct {
		name string
		f    func(*FallbackGroup)
	}{{"idle too short", func(g *FallbackGroup) { g.IdleTimeout = "2m" }}, {"invalid idle", func(g *FallbackGroup) { g.IdleTimeout = "oops" }}, {"idle over limit", func(g *FallbackGroup) { g.IdleTimeout = "25h" }}, {"default interval exceeds idle", func(g *FallbackGroup) { g.Interval = ""; g.IdleTimeout = "2m" }}, {"fallback fields", func(g *FallbackGroup) { g.Type = "fallback" }}} {
		t.Run(test.name, func(t *testing.T) {
			x := cloneJSON(s)
			test.f(&x.Groups[0])
			if validateGroups(x, p) == nil {
				t.Fatal("accepted invalid settings")
			}
		})
	}
}
