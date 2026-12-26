package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestClientSourceIsPreserved(t *testing.T) {
	var c coreConnection
	if e := json.Unmarshal([]byte(`{"metadata":{"sourceIP":"192.168.1.12","network":"udp"}}`), &c); e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(c)
	if e != nil || !strings.Contains(string(b), `"sourceIP":"192.168.1.12"`) {
		t.Fatalf("source lost: %s, %v", b, e)
	}
}
