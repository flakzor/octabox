package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubscriptionDecodeAndAddress(t *testing.T) {
	data := "vless://00000000-0000-4000-8000-000000000001@example.com:443#First\ntrojan://pass@example.com:443#Second"
	for _, x := range []string{data, base64.StdEncoding.EncodeToString([]byte(data)), base64.RawURLEncoding.EncodeToString([]byte(data))} {
		lines, err := decodeSubscription([]byte(x))
		if err != nil || len(lines) != 2 {
			t.Fatalf("decode: %v %v", lines, err)
		}
	}
	for _, x := range []string{"", strings.Repeat("x\n", 1001)} {
		if _, err := decodeSubscription([]byte(x)); err == nil {
			t.Fatalf("accepted %q", x[:min(len(x), 20)])
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "100.64.0.1", "192.168.1.1", "169.254.169.254", "::1", "fc00::1", "2001:db8::1", "::ffff:127.0.0.1", "64:ff9b::7f00:1", "2002:7f00:1::1"} {
		if publicAddress(netip.MustParseAddr(ip)) {
			t.Fatal("accepted private", ip)
		}
	}
	for _, ip := range []string{"1.1.2.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if !publicAddress(netip.MustParseAddr(ip)) {
			t.Fatal("rejected public", ip)
		}
	}
	for _, u := range []string{"http://example.com", "https://user:pass@example.com/sub", "file:///tmp/x", "https://example.com/sub#secret"} {
		if _, err := validateSubscriptionURL(u); err == nil {
			t.Fatal("accepted", u)
		}
	}
}
func TestSubscriptionPlan(t *testing.T) {
	s := DefaultSettings()
	sub := Subscription{ID: "sub", Name: "test", URL: "https://example.com/sub"}
	one := "vless://00000000-0000-4000-8000-000000000001@server.example:443#First"
	two := "trojan://password@server.example:443#Second"
	ns, p, items, err := makeSubscriptionPlan(s, nil, sub, []string{one, two, "ss://abc"})
	if err != nil || len(p) != 2 || len(items) != 3 || len(ns.Subscriptions) != 1 {
		t.Fatal(err, items)
	}
	id := p[0].ID
	p[0].Enabled = false
	changed := strings.Replace(one, "server.example:443", "new.example:443", 1)
	ns2, p2, items, err := makeSubscriptionPlan(ns, p, sub, []string{changed})
	if err != nil || p2[0].ID != id || p2[0].Enabled || p2[0].VLESS.Server != "new.example" || !p2[1].SubscriptionMissing {
		t.Fatal(err, p2, items)
	}
	p2[0].VLESS.SNI = "manual.example"
	_, p3, items, err := makeSubscriptionPlan(ns2, p2, sub, []string{one})
	if err != nil || p3[0].VLESS.SNI != "manual.example" {
		t.Fatal(err, items)
	}
	found := false
	for _, i := range items {
		found = found || i.Action == "conflict"
	}
	if !found {
		t.Fatal("missing local-edit conflict")
	}
	_, p4, items, err := makeSubscriptionPlan(ns, p, sub, []string{one, one})
	if err != nil || p4[0].ID != p[0].ID || p4[0].VLESS.Server != p[0].VLESS.Server {
		t.Fatal(err, items)
	}
}

func TestSubscriptionHandlersLifecycle(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	feed := "vless://00000000-0000-4000-8000-000000000001@example.com:443#First"
	a := &App{store: store, subscriptionFetch: func(_ context.Context, _ string) ([]byte, error) { return []byte(feed), nil }}
	call := func(handler func(http.ResponseWriter, *http.Request), data any) (int, map[string]any) {
		b, _ := json.Marshal(data)
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/", bytes.NewReader(b)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	code, out := call(a.previewSubscription, map[string]any{"name": "Home", "url": "https://example.com/sub"})
	if code != 200 {
		t.Fatal(code, out)
	}
	before, p := store.Snapshot()
	if len(before.Subscriptions) != 0 || len(p) != 0 {
		t.Fatal("preview changed storage")
	}
	token := out["token"].(string)
	code, out = call(a.applySubscription, map[string]any{"token": token})
	if code != 200 {
		t.Fatal(code, out)
	}
	cur, p := store.Snapshot()
	if len(cur.Subscriptions) != 1 || len(p) != 1 {
		t.Fatal("not saved")
	}
	subID := cur.Subscriptions[0].ID
	profileID := p[0].ID
	reloaded := NewStore(s.ConfigDir)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	rs, rp := reloaded.Snapshot()
	if len(rs.Subscriptions) != 1 || len(rp) != 1 || rp[0].SubscriptionID != subID {
		t.Fatal("subscription did not survive reload")
	}
	info, err := os.Stat(filepath.Join(s.ConfigDir, "settings.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("insecure subscription file permissions", err)
	}
	// A stale preview must never overwrite newer settings, and cannot be reused.
	code, out = call(a.previewSubscription, map[string]any{"id": subID})
	if code != 200 {
		t.Fatal(code, out)
	}
	token = out["token"].(string)
	if err := store.UpdateSettings(func(v *Settings) { v.TestURL = "https://example.com/test" }); err != nil {
		t.Fatal(err)
	}
	code, _ = call(a.applySubscription, map[string]any{"token": token})
	if code != 409 {
		t.Fatal("stale plan accepted", code)
	}
	code, _ = call(a.applySubscription, map[string]any{"token": token})
	if code != 409 {
		t.Fatal("reused token", code)
	}
	feed = strings.Replace(feed, "example.com:443", "new.example.com:443", 1)
	code, out = call(a.previewSubscription, map[string]any{"id": subID})
	if code != 200 {
		t.Fatal(code, out)
	}
	code, out = call(a.applySubscription, map[string]any{"token": out["token"]})
	if code != 200 {
		t.Fatal(code, out)
	}
	_, p = store.Snapshot()
	if p[0].ID != profileID || p[0].VLESS.Server != "new.example.com" {
		t.Fatal("identity lost", p)
	}
	code, out = call(a.deleteSubscription, map[string]any{"id": subID})
	if code != 200 {
		t.Fatal(code, out)
	}
	cur, p = store.Snapshot()
	if len(cur.Subscriptions) != 0 || len(p) != 1 || p[0].ID != profileID || p[0].SubscriptionID != "" {
		t.Fatal("delete affected profiles", p)
	}
}
func TestSubscriptionFetchBlocksLocal(t *testing.T) {
	for _, u := range []string{"https://127.0.0.1/", "https://[::1]/"} {
		if _, err := fetchSubscription(context.Background(), u); err == nil {
			t.Fatal("local address allowed")
		}
	}
}
func TestSubscriptionHTTPSResponse(t *testing.T) {
	link := "vless://00000000-0000-4000-8000-000000000001@example.com:443#First"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "octabox/"+version {
			t.Error("wrong user agent")
		}
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(link))))
		case "/large":
			w.Write([]byte(strings.Repeat("x", maxSubscriptionBytes+1)))
		case "/fail":
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	data, err := fetchSubscriptionResponse(context.Background(), server.URL+"/ok", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	lines, err := decodeSubscription(data)
	if err != nil || len(lines) != 1 || lines[0] != link {
		t.Fatal(err)
	}
	for _, path := range []string{"/large", "/fail"} {
		if _, err := fetchSubscriptionResponse(context.Background(), server.URL+path, server.Client()); err == nil {
			t.Fatal("accepted", path)
		}
	}
}
func TestSubscriptionUpdatePreservesBindingsAndRestarts(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	feed := "vless://00000000-0000-4000-8000-000000000001@example.com:443#Primary"
	a := &App{store: store, subscriptionFetch: func(context.Context, string) ([]byte, error) { return []byte(feed), nil }}
	call := func(handler func(http.ResponseWriter, *http.Request), body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/", bytes.NewReader(b)))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	code, prev := call(a.previewSubscription, map[string]string{"url": "https://example.com/sub", "name": "Home"})
	if code != 200 {
		t.Fatal(prev)
	}
	code, res := call(a.applySubscription, map[string]any{"token": prev["token"]})
	if code != 200 {
		t.Fatal(res)
	}
	s, p := store.Snapshot()
	id := p[0].ID
	sub := s.Subscriptions[0].ID
	s.Groups = []FallbackGroup{{ID: "g", Name: "Group", Type: "urltest", Profiles: []string{id}}}
	s.Inbounds[0].Target = "group:g"
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	if err := coreRunner.Start(s, p); err != nil {
		t.Fatal(err)
	}
	defer coreRunner.Stop()
	_, oldPID, _, _ := coreRunner.Running()
	feed = strings.Replace(feed, "example.com:443", "new.example.com:443", 1)
	code, prev = call(a.previewSubscription, map[string]string{"id": sub})
	if code != 200 {
		t.Fatal(prev)
	}
	code, res = call(a.applySubscription, map[string]any{"token": prev["token"]})
	if code != 200 || res["restarted"] != true {
		t.Fatal(code, res)
	}
	next, np := store.Snapshot()
	running, pid, _, _ := coreRunner.Running()
	if !running || pid == oldPID || np[0].ID != id || next.Groups[0].Profiles[0] != id || next.Inbounds[0].Target != "group:g" {
		t.Fatal("lost binding or failed to restart")
	}
}
