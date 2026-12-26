package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestHysteria2AdvancedDurations(t *testing.T) {
	p := hy2TestProfile()
	before, err := buildHysteria2Outbound(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"hop_interval_max", "idle_timeout", "keep_alive_period"} {
		if _, ok := before[k]; ok {
			t.Fatalf("empty field generated: %s", k)
		}
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var restored Profile
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	after, err := buildHysteria2Outbound(restored)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("old profile changed: %v", err)
	}
	o := p.Hysteria2
	o.Ports = "1000-1002"
	o.HopInterval = "30s"
	o.HopIntervalMax = "2m"
	o.IdleTimeout = "2m"
	o.KeepAlivePeriod = "30s"
	out, err := buildHysteria2Outbound(p)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"hop_interval": "30s", "hop_interval_max": "2m", "idle_timeout": "2m", "keep_alive_period": "30s"} {
		if out[k] != v {
			t.Fatalf("%s: %#v", k, out[k])
		}
	}
	data, _ = json.Marshal(p)
	if err = json.Unmarshal(data, &restored); err != nil || !reflect.DeepEqual(p.Hysteria2, restored.Hysteria2) {
		t.Fatalf("round trip: %v", err)
	}
	link, err := encodeHysteria2(&p)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"hop_interval_max", "idle_timeout", "keep_alive_period"} {
		if strings.Contains(link, key) {
			t.Fatalf("unexpected link parameter %s", key)
		}
	}
	for _, tt := range []struct {
		name   string
		change func(*Hysteria2Options)
	}{
		{"missing min", func(o *Hysteria2Options) { o.HopInterval = "" }}, {"missing ports", func(o *Hysteria2Options) { o.Ports = "" }}, {"min too small", func(o *Hysteria2Options) { o.HopInterval = "4s" }}, {"max below min", func(o *Hysteria2Options) { o.HopIntervalMax = "20s" }}, {"max invalid", func(o *Hysteria2Options) { o.HopIntervalMax = "oops" }}, {"idle zero", func(o *Hysteria2Options) { o.IdleTimeout = "0s" }}, {"idle negative", func(o *Hysteria2Options) { o.IdleTimeout = "-1s" }}, {"keep invalid", func(o *Hysteria2Options) { o.KeepAlivePeriod = "1" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q := *o
			tt.change(&q)
			pp := p
			pp.Hysteria2 = &q
			if _, err := buildHysteria2Outbound(pp); err == nil {
				t.Fatal("invalid duration accepted")
			}
		})
	}
	o.HopIntervalMax = "30s"
	if _, err = buildHysteria2Outbound(p); err != nil {
		t.Fatal(err)
	}
}
