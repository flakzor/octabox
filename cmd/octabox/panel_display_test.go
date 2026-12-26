package main

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestPanelDisplayPersistence(t *testing.T) {
	dir := t.TempDir()
	st := openTestStore(t, dir)
	a := &App{store: st}
	if err := st.UpdateSettings(func(s *Settings) {
		s.Inbounds = []ManagedInbound{{ID: "one"}, {ID: "two"}}
		s.LogLevel = "debug"
		s.Groups = []FallbackGroup{{ID: "g1"}, {ID: "g2"}}
		s.Subscriptions = []Subscription{{ID: "s1"}, {ID: "s2"}}
	}); err != nil {
		t.Fatal(err)
	}
	req := func(body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		a.updatePanelDisplay(w, httptest.NewRequest("POST", "/api/panel-display", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
	req(`{"hideConnections":true}`, 200)
	req(`{"inboundOrder":["two","one"]}`, 200)
	req(`{"routeOrder":["one","two"]}`, 200)
	req(`{"groupOrder":["g2","g1"]}`, 200)
	req(`{"subscriptionOrder":["s2","s1"]}`, 200)
	req(`{"groupOrder":["g1","g1"]}`, 400)
	req(`{"subscriptionOrder":["s1"]}`, 400)
	req(`{"inboundOrder":["one","one"]}`, 400)
	req(`{"inboundOrder":["one"]}`, 400)
	req(`{"routeOrder":["one","one"]}`, 400)
	req(`{"routeOrder":["one"]}`, 400)
	req(`{"inboundOrder":["two","one"],"routeOrder":["one","two"]}`, 400)
	req(`{"hideConnections":false,"inboundOrder":[]}`, 400)
	after := openTestStore(t, dir).Settings
	if !after.PanelDisplay.HideConnections || !reflect.DeepEqual(after.PanelDisplay.InboundOrder, []string{"two", "one"}) || !reflect.DeepEqual(after.PanelDisplay.RouteOrder, []string{"one", "two"}) || !reflect.DeepEqual(after.PanelDisplay.GroupOrder, []string{"g2", "g1"}) || !reflect.DeepEqual(after.PanelDisplay.SubscriptionOrder, []string{"s2", "s1"}) || after.Groups[0].ID != "g1" || after.Subscriptions[0].ID != "s1" || after.LogLevel != "debug" {
		t.Fatalf("not preserved: %+v", after)
	}
}

func TestPanelDisplayDoesNotChangeCoreConfig(t *testing.T) {
	s := DefaultSettings()
	before, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.PanelDisplay = PanelDisplay{HideConnections: true, ProfileOrder: []string{"p"}, InboundOrder: []string{"i"}, RouteOrder: []string{"r"}, GroupOrder: []string{"g"}, SubscriptionOrder: []string{"s"}}
	after, err := buildConfig(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("presentation settings altered core configuration")
	}
}
