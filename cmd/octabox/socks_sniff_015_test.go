package main

import "testing"

func TestSOCKSSniffOptionalAndBoundToInbound(t *testing.T) {
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{
		{ID: "a", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 10001, Target: "direct", Sniff: true},
		{ID: "b", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 10002, Target: "direct"},
	}
	cfg, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg["route"].(map[string]interface{})["rules"].([]interface{})
	if len(rules) != 3 {
		t.Fatalf("unexpected rules %v", rules)
	}
	rule := rules[0].(map[string]interface{})
	if rule["action"] != "sniff" || rule["inbound"].([]string)[0] != "a" {
		t.Fatalf("wrong sniff rule: %v", rule)
	}
	for _, i := range []int{1, 2} {
		if rules[i].(map[string]interface{})["action"] != "route" {
			t.Fatal(rules)
		}
	}
	s.Inbounds[0].Sniff = false
	cfg, err = buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["route"].(map[string]interface{})["rules"].([]interface{})) != 2 {
		t.Fatal("unexpected sniff by default")
	}
}
