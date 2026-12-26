package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOutboundTestCooldown(t *testing.T) {
	var l testLimiter
	now := time.Now()
	if ok, _ := l.start(now); !ok {
		t.Fatal("first rejected")
	}
	if ok, _ := l.start(now); ok {
		t.Fatal("parallel test accepted")
	}
	l.finish(now)
	if ok, n := l.start(now); !ok || n != 0 {
		t.Fatalf("not released immediately: %v %d", ok, n)
	}
}
func TestOutboundTestCooldownConcurrent(t *testing.T) {
	var l testLimiter
	var n atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.start(time.Now()); ok {
				n.Add(1)
			}
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("started %d", n.Load())
	}
}
func TestOutboundTestCooldownAPI(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(s *Settings) { s.CorePath = "/nonexistent/core" }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	call := func(target string) *httptest.ResponseRecorder {
		data, _ := json.Marshal(map[string]string{"target": target})
		w := httptest.NewRecorder()
		a.testProfile(w, httptest.NewRequest("POST", "/api/test", bytes.NewReader(data)))
		return w
	}
	first := call("direct")
	if first.Code != 400 {
		t.Fatalf("first %d %s", first.Code, first.Body.String())
	}
	var data map[string]interface{}
	json.Unmarshal(first.Body.Bytes(), &data)
	if data["testCooldownSeconds"] != float64(0) {
		t.Fatal(data)
	}
	second := call("direct")
	if second.Code != 400 {
		t.Fatalf("second %d %s", second.Code, second.Body.String())
	}
	state := httptest.NewRecorder()
	a.state(state, httptest.NewRequest("GET", "/api/state", nil))
	json.Unmarshal(state.Body.Bytes(), &data)
	if data["testCooldownSeconds"].(float64) != 0 {
		t.Fatal(data)
	}
	block := call("block")
	if block.Code != 200 {
		t.Fatal(block.Code)
	}
}
