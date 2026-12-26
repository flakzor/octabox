package main

import (
	"strings"
	"testing"
)

func TestNeutralLinkOptions121(t *testing.T) {
	link := "vless://00000000-0000-4000-8000-000000000001@example.com:443?encryption=none&security=reality&type=tcp&headerType=none&flow=xtls-rprx-vision&fp=edge&echForceQuery=none#test"
	p, err := parseVLESS(link)
	if err != nil {
		t.Fatal(err)
	}
	if w := profileWarnings(*p); len(w) != 0 {
		t.Fatalf("neutral values warned: %v", w)
	}
	for _, tc := range []struct{ key, value, network, security string }{{"headerType", "http", "tcp", "reality"}, {"headerType", "unknown", "tcp", "reality"}, {"headerType", "none", "ws", "reality"}, {"echForceQuery", "full", "tcp", "reality"}, {"echForceQuery", "half", "tcp", "reality"}, {"echForceQuery", "none", "tcp", "tls"}, {"ech", "config", "tcp", "reality"}} {
		t.Run(tc.key+tc.value+tc.network+tc.security, func(t *testing.T) {
			q := cloneJSON(*p)
			q.VLESS.Extra = map[string]string{tc.key: tc.value}
			q.VLESS.Network = tc.network
			q.VLESS.Security = tc.security
			if w := profileWarnings(q); len(w) == 0 || !strings.Contains(strings.Join(w, " "), tc.key) {
				t.Fatalf("missing warning: %v", w)
			}
		})
	}
	p.VLESS.Network = "mkcp"
	p.VLESS.Extra = map[string]string{"headerType": "none"}
	if w := profileWarnings(*p); len(w) != 0 {
		t.Fatal(w)
	}
}
func TestDeletedSubscriptionProfileIsAddedAgain(t *testing.T) {
	s := DefaultSettings()
	sub := Subscription{ID: "s", Name: "Test", URL: "https://example.com/sub"}
	line := "vless://00000000-0000-4000-8000-000000000001@example.com:443#Primary"
	s, profiles, _, err := makeSubscriptionPlan(s, nil, sub, []string{line})
	if err != nil || len(profiles) != 1 {
		t.Fatal(err)
	}
	oldID := profiles[0].ID
	s, profiles, items, err := makeSubscriptionPlan(s, []Profile{}, sub, []string{line})
	if err != nil || len(profiles) != 1 || len(items) != 1 || items[0].Action != "add" || profiles[0].ID == oldID || !profiles[0].Enabled {
		t.Fatal("expected new enabled profile with new ID", err, items)
	}
	_, profiles, items, err = makeSubscriptionPlan(s, []Profile{}, sub, []string{line, line})
	if err != nil || len(profiles) != 0 || items[0].Action != "ambiguous" {
		t.Fatal("duplicate records not guarded", err, items)
	}
}
