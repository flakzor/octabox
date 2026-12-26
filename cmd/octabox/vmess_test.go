package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestVMessShareAndOutbound(t *testing.T) {
	for _, net := range []string{"tcp", "ws", "grpc", "httpupgrade"} {
		p := Profile{Name: "vmess test", Type: "vmess", Enabled: true, VMess: &VMessOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Cipher: "aes-128-gcm", Security: "tls", Network: net, SNI: "example.com"}}
		if net == "ws" || net == "httpupgrade" {
			p.VMess.Path = "/abc"
			p.VMess.Host = "example.com"
		}
		if net == "grpc" {
			p.VMess.ServiceName = "hello"
		}
		if err := validateProfileInput(p); err != nil {
			t.Fatal(err)
		}
		s, err := encodeVMess(&p)
		if err != nil {
			t.Fatal(err)
		}
		q, err := parseVMess(s)
		if err != nil {
			t.Fatal(err)
		}
		if q.VMess.Network != net || q.VMess.ServiceName != p.VMess.ServiceName || q.VMess.Cipher != "aes-128-gcm" {
			t.Fatalf("roundtrip %#v", q.VMess)
		}
		o, err := buildOutbound(*q)
		if err != nil {
			t.Fatal(err)
		}
		if o["type"] != "vmess" || o["security"] != "aes-128-gcm" {
			t.Fatalf("bad outbound %#v", o)
		}
	}
}
func TestVMessRejectUnsupported(t *testing.T) {
	for _, v := range []string{`{"v":"2","add":"example.com","port":"443","id":"00000000-0000-4000-8000-000000000001","type":"http"}`, `{"v":"2","encryption":"bogus"}`} {
		_, err := parseVMess("vmess://" + base64.StdEncoding.EncodeToString([]byte(v)))
		if err == nil {
			t.Fatal("unsupported field accepted", v)
		}
	}
	for _, net := range []string{"xhttp", "kcp", "bogus"} {
		p := Profile{Name: "x", Type: "vmess", VMess: &VMessOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Network: net}}
		_, err := buildOutbound(p)
		if err == nil || !strings.Contains(err.Error(), "транспорт") {
			t.Fatal(net, err)
		}
	}
}

func TestVMessExportOnlyActiveTransportFields(t *testing.T) {
	p := Profile{Name: "switch", Type: "vmess", VMess: &VMessOptions{Server: "example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Cipher: "auto", Security: "tls", Network: "tcp", Host: "ws.example", Path: "/ws", ServiceName: "svc"}}
	for _, tc := range []struct{ net, host, path, svc string }{{"tcp", "", "", ""}, {"ws", "ws.example", "/ws", ""}, {"httpupgrade", "ws.example", "/ws", ""}, {"grpc", "", "", "svc"}} {
		p.VMess.Network = tc.net
		link, err := encodeVMess(&p)
		if err != nil {
			t.Fatal(err)
		}
		out, err := parseVMess(link)
		if err != nil {
			t.Fatal(err)
		}
		v := out.VMess
		if v.Host != tc.host || v.Path != tc.path || v.ServiceName != tc.svc {
			t.Fatalf("%s: %#v", tc.net, v)
		}
	}
	if p.VMess.Host != "ws.example" || p.VMess.Path != "/ws" || p.VMess.ServiceName != "svc" {
		t.Fatal("profile values lost")
	}
}
