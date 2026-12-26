package main

import (
	"encoding/json"
	"testing"
)

func TestNaiveUOTv2(t *testing.T) {
	for _, quic := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			o := &NaiveOptions{Server: "example.com", Port: 443, QUIC: quic, UDPOverTCP: enabled}
			encoded, err := json.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			var decoded NaiveOptions
			if err = json.Unmarshal(encoded, &decoded); err != nil || decoded.UDPOverTCP != enabled {
				t.Fatalf("roundtrip %s %v", encoded, err)
			}
			out, err := buildNaiveOutbound(Profile{Name: "naive", Naive: &decoded})
			if err != nil {
				t.Fatal(err)
			}
			uot, exists := out["udp_over_tcp"]
			if exists != enabled {
				t.Fatalf("enabled=%v uot=%#v", enabled, uot)
			}
			if enabled {
				opt := uot.(map[string]interface{})
				if opt["enabled"] != true || opt["version"] != 2 {
					t.Fatalf("wrong uot: %#v", opt)
				}
			}
			if _, exists = out["quic"]; exists != quic {
				t.Fatalf("quic=%v outbound=%#v", quic, out)
			}
		}
	}
}
