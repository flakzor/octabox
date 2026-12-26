package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSubscriptionCleanupSafeguards(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	sub := Subscription{ID: "sub", Name: "Home", URL: "https://example.com/sub"}
	mk := func(name string) string {
		return fmt.Sprintf("vless://00000000-0000-4000-8000-000000000001@%s.example:443#%s", strings.ToLower(name), name)
	}
	initial := []string{mk("Live"), mk("Bound"), mk("Edited"), mk("Free"), mk("Returned")}
	s, p, _, err := makeSubscriptionPlan(s, nil, sub, initial)
	if err != nil {
		t.Fatal(err)
	}
	s, p, _, err = makeSubscriptionPlan(s, p, sub, initial[:1])
	if err != nil {
		t.Fatal(err)
	}
	index := map[string]int{}
	for i, v := range p {
		index[v.Name] = i
	}
	p[index["Edited"]].VLESS.SNI = "local.example"
	s.Groups = []FallbackGroup{{ID: "g", Name: "Group", Type: "urltest", Profiles: []string{p[index["Bound"]].ID}}}
	if err = store.replaceBackup(s, p); err != nil {
		t.Fatal(err)
	}
	feed := mk("Live") + "\n" + mk("Returned")
	a := &App{store: store, subscriptionFetch: func(context.Context, string) ([]byte, error) { return []byte(feed), nil }}
	call := func(handler func(http.ResponseWriter, *http.Request), body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/", bytes.NewReader(b)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	code, out := call(a.previewSubscriptionCleanup, map[string]string{"id": "sub"})
	if code != 200 {
		t.Fatal(code, out)
	}
	eligible := out["candidates"].([]any)
	blocked := out["blocked"].([]any)
	if len(eligible) != 1 || eligible[0].(map[string]any)["name"] != "Free" || len(blocked) != 2 {
		t.Fatal("unexpected preview", out)
	}
	_, after := store.Snapshot()
	if len(after) != 5 {
		t.Fatal("preview mutated storage")
	}
	token := out["token"].(string)
	// Stale plan never removes profiles.
	if err := store.UpdateSettings(func(x *Settings) { x.TestURL = "https://example.com/test" }); err != nil {
		t.Fatal(err)
	}
	code, _ = call(a.applySubscriptionCleanup, map[string]string{"token": token})
	if code != 409 {
		t.Fatal("stale plan accepted", code)
	}
	// Any unsupported or invalid entry blocks entire operation.
	feed += "\nss://unsupported"
	code, _ = call(a.previewSubscriptionCleanup, map[string]string{"id": "sub"})
	if code != 400 {
		t.Fatal("unsupported entry did not block", code)
	}
	feed = mk("Live") + "\n" + mk("Returned")
	code, out = call(a.previewSubscriptionCleanup, map[string]string{"id": "sub"})
	if code != 200 {
		t.Fatal(out)
	}
	code, result := call(a.applySubscriptionCleanup, map[string]any{"token": out["token"]})
	if code != 200 || result["removed"] != float64(1) {
		t.Fatal(code, result)
	}
	settings, after := store.Snapshot()
	if len(after) != 4 || len(settings.Groups) != 1 {
		t.Fatal("unexpected deletion", after)
	}
	names := map[string]bool{}
	for _, v := range after {
		names[v.Name] = true
	}
	if names["Free"] || !names["Bound"] || !names["Edited"] || !names["Returned"] {
		t.Fatal("removed wrong profiles", names)
	}
}
func TestSubscriptionCleanupFailureAndAmbiguity(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	sub := Subscription{ID: "s", Name: "Test", URL: "https://example.com/sub"}
	aLine := "vless://00000000-0000-4000-8000-000000000001@example.com:443#A"
	bLine := strings.Replace(aLine, "#A", "#B", 1)
	s, p, _, _ := makeSubscriptionPlan(s, nil, sub, []string{aLine, bLine})
	s, p, _, _ = makeSubscriptionPlan(s, p, sub, []string{aLine})
	if err := store.replaceBackup(s, p); err != nil {
		t.Fatal(err)
	}
	feed := ""
	a := &App{store: store, subscriptionFetch: func(context.Context, string) ([]byte, error) {
		if feed == "error" {
			return nil, fmt.Errorf("network failed")
		}
		return []byte(feed), nil
	}}
	for _, f := range []string{"error", "", aLine + "\n" + aLine, aLine + "\n" + "vless://broken"} {
		feed = f
		w := httptest.NewRecorder()
		a.previewSubscriptionCleanup(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"s"}`)))
		if w.Code != 400 {
			t.Fatal("unsafe feed accepted", f, w.Code)
		}
		_, pp := store.Snapshot()
		if len(pp) != 2 {
			t.Fatal("failure modified profiles")
		}
	}
}
func TestReturningEditedProfileIsNotMissing(t *testing.T) {
	s := DefaultSettings()
	sub := Subscription{ID: "s", Name: "Test", URL: "https://example.com/sub"}
	a := "vless://00000000-0000-4000-8000-000000000001@example.com:443#A"
	b := strings.Replace(a, "#A", "#B", 1)
	s, p, _, _ := makeSubscriptionPlan(s, nil, sub, []string{a, b})
	s, p, _, _ = makeSubscriptionPlan(s, p, sub, []string{a})
	p[1].VLESS.SNI = "local.example"
	_, next, items, err := makeSubscriptionPlan(s, p, sub, []string{a, b})
	if err != nil || next[1].SubscriptionMissing || next[1].VLESS.SNI != "local.example" {
		t.Fatal("returning edited profile must not be missing", err, items)
	}
}
func TestCleanupPreviewInvalidatedByFailedUpdate(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	sub := Subscription{ID: "s", Name: "Test", URL: "https://example.com/sub"}
	aLine := "vless://00000000-0000-4000-8000-000000000001@example.com:443#A"
	bLine := strings.Replace(aLine, "#A", "#B", 1)
	s, p, _, _ := makeSubscriptionPlan(s, nil, sub, []string{aLine, bLine})
	s, p, _, _ = makeSubscriptionPlan(s, p, sub, []string{aLine})
	if err := store.replaceBackup(s, p); err != nil {
		t.Fatal(err)
	}
	failing := false
	a := &App{store: store, subscriptionFetch: func(context.Context, string) ([]byte, error) {
		if failing {
			return nil, fmt.Errorf("network unavailable")
		}
		return []byte(aLine), nil
	}}
	w := httptest.NewRecorder()
	a.previewSubscriptionCleanup(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"s"}`)))
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	failing = true
	w = httptest.NewRecorder()
	a.previewSubscription(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"s"}`)))
	if w.Code != 400 {
		t.Fatal("expected failure")
	}
	payload, _ := json.Marshal(map[string]any{"token": out["token"]})
	w = httptest.NewRecorder()
	a.applySubscriptionCleanup(w, httptest.NewRequest("POST", "/", bytes.NewReader(payload)))
	if w.Code != 409 {
		t.Fatal("old cleanup token survived failed update", w.Code)
	}
	_, p = store.Snapshot()
	if len(p) != 2 {
		t.Fatal("deleted during failure")
	}
}
