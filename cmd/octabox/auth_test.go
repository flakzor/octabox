package main

import (
	"bytes"
	"context"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLANPolicy(t *testing.T) {
	for _, v := range []struct {
		remote, local string
		ok            bool
	}{
		{"10.64.0.4:3000", "192.168.1.1:9090", true},
		{"192.168.10.20:3000", "10.0.0.1:9090", true},
		{"172.16.0.1:1", "172.31.255.254:9090", true},
		{"[fd00::2]:3000", "[fd00::1]:9090", true},
		{"[::ffff:10.64.0.4]:3000", "192.168.1.1:9090", true},
		{"8.8.8.8:3000", "192.168.1.1:9090", false},
		{"10.1.1.2:3000", "8.8.8.8:9090", false},
		{"100.64.0.1:3000", "10.0.0.1:9090", false},
		{"169.254.1.2:3000", "10.0.0.1:9090", false},
		{"[fe80::2%eth0]:3000", "[fd00::1]:9090", false},
		{"127.0.0.1:3000", "127.0.0.1:9090", true},
		{"10.0.0.2:3000", "127.0.0.1:9090", false},
		{"bad", "127.0.0.1:9090", false},
	} {
		if got := lanAllowed(v.remote, v.local, nil, nil); got != v.ok {
			t.Errorf("%s -> %s got %v", v.remote, v.local, got)
		}
	}
}
func TestPasswordSessionsAndRevocation(t *testing.T) {
	d := t.TempDir()
	store := NewStore(d)
	a := &App{store: store}
	h, _ := bcrypt.GenerateFromPassword([]byte("a strong password"), bcrypt.MinCost)
	if err := atomicWrite(filepath.Join(d, "password.hash"), h, 0600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"a strong password"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.login(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || strings.Contains(c.Value, "password") {
		t.Fatal("bad cookie")
	}
	handler := a.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	check := func() int {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.AddCookie(c)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if check() != 204 {
		t.Fatal("session not valid")
	}
	h, _ = bcrypt.GenerateFromPassword([]byte("another password"), bcrypt.MinCost)
	atomicWrite(filepath.Join(d, "password.hash"), h, 0600)
	if check() != 401 {
		t.Fatal("session not revoked")
	}
	body, _ := json.Marshal(map[string]string{"password": "bad"})
	for i := 0; i < 6; i++ {
		r := httptest.NewRequest("POST", "/api/login", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.login(w, r)
		if i == 5 && w.Code != 429 {
			t.Fatal("no rate limit")
		}
	}
}
func TestLANPolicyInterfaceAndSubnets(t *testing.T) {
	ifaceIPs := []net.IP{net.ParseIP("192.168.1.1")}
	_, vpn, _ := net.ParseCIDR("10.64.0.0/16")
	subnets := []*net.IPNet{vpn}
	for _, v := range []struct {
		remote, local string
		iface         []net.IP
		subs          []*net.IPNet
		ok            bool
	}{
		// LAN client to the interface address: allowed.
		{"192.168.1.10:3000", "192.168.1.1:9090", ifaceIPs, nil, true},
		// RFC1918 neighbour on the provider side: destination is the WAN
		// address, not the LAN interface — denied in interface mode.
		{"10.5.0.9:3000", "10.5.0.1:9090", ifaceIPs, nil, false},
		// Configured VPN subnet reaches the panel on any destination.
		{"10.64.3.4:3000", "10.5.0.1:9090", ifaceIPs, subnets, true},
		// Public source never passes interface mode.
		{"8.8.8.8:3000", "192.168.1.1:9090", ifaceIPs, subnets, false},
		// Compatibility fallback without interface: both-private rule.
		{"10.64.3.4:3000", "192.168.1.1:9090", nil, nil, true},
		{"10.5.0.9:3000", "10.5.0.1:9090", nil, nil, true},
	} {
		if got := lanAllowed(v.remote, v.local, v.iface, v.subs); got != v.ok {
			t.Errorf("%s -> %s (iface=%v subs=%v) got %v, want %v", v.remote, v.local, v.iface != nil, v.subs != nil, got, v.ok)
		}
	}
	if out, err := normalizeWebAllowedSubnets([]string{"10.64.0.1/16", " 10.64.0.0/16 ", "192.168.1.0/24"}); err != nil || len(out) != 2 || out[0] != "10.64.0.0/16" {
		t.Fatalf("normalize subnets: %v %v", out, err)
	}
	if _, err := normalizeWebAllowedSubnets([]string{"10.64.0.0/33"}); err == nil {
		t.Fatal("invalid CIDR accepted")
	}
}
func TestLANHandlerDeniesForwardedHeaders(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	h := a.lanOnly("no-such-interface", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "8.8.8.8:45"
	r.Header.Set("X-Forwarded-For", "127.0.0.1")
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9090}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
func TestPasswordFilePermissions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "password.hash")
	os.WriteFile(p, []byte("old"), 0666)
	if err := atomicWrite(p, []byte("hash"), 0600); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(p)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
}
