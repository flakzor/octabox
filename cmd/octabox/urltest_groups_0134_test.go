package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestURLTestGroupConfigAndCompatibility(t *testing.T) {
	s, p := groupFixture()
	before, err := buildConfig(s, p)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(s)
	var old Settings
	if err = json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	after, err := buildConfig(old, p)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("legacy configuration changed %v", err)
	}
	s.Groups[0].Type = "urltest"
	s.Groups[0].URL = "http://127.0.0.1:8080/check"
	s.Groups[0].Interval = "10s"
	s.Groups[0].BlacklistTimeout = ""
	out, err := buildConfig(s, p)
	if err != nil {
		t.Fatal(err)
	}
	var group map[string]interface{}
	for _, v := range out["outbounds"].([]interface{}) {
		m := v.(map[string]interface{})
		if m["tag"] == "fallback-g1" {
			group = m
		}
	}
	if group == nil || group["type"] != "urltest" || group["url"] != "http://127.0.0.1:8080/check" || group["interval"] != "10s" {
		t.Fatal(group)
	}
	if _, ok := group["blacklist_timeout"]; ok {
		t.Fatal(group)
	}
	if _, ok := group["interrupt_exist_connections"]; ok {
		t.Fatal(group)
	}
	data, _ := json.Marshal(s)
	var round Settings
	if err = json.Unmarshal(data, &round); err != nil || !reflect.DeepEqual(s.Groups, round.Groups) {
		t.Fatalf("persistence %v", err)
	}
	for _, tc := range []struct {
		name string
		f    func(*FallbackGroup)
	}{{"invalid URL", func(g *FallbackGroup) { g.URL = "file:///test" }}, {"credentials", func(g *FallbackGroup) { g.URL = "https://user:pass@example.com" }}, {"too fast", func(g *FallbackGroup) { g.Interval = "1s" }}, {"above idle", func(g *FallbackGroup) { g.Interval = "31m" }}, {"bad duration", func(g *FallbackGroup) { g.Interval = "bad" }}, {"unknown mode", func(g *FallbackGroup) { g.Type = "unknown" }}} {
		t.Run(tc.name, func(t *testing.T) {
			x := cloneJSON(s)
			tc.f(&x.Groups[0])
			if validateGroups(x, p) == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	s.Groups[0].Interval = ""
	s.Groups[0].URL = ""
	if _, err = buildConfig(s, p); err != nil {
		t.Fatal(err)
	}
}
