package main

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDualProbeTruthTable(t *testing.T) {
	tests := []struct {
		name        string
		codes       [2]int
		errs        [2]error
		ok, unknown bool
	}{
		{"both-success", [2]int{204, 200}, [2]error{}, true, false},
		{"first-success", [2]int{204, 503}, [2]error{}, true, false},
		{"second-success", [2]int{503, 204}, [2]error{}, true, false},
		{"both-failed", [2]int{503, 0}, [2]error{nil, errors.New("outbound timeout")}, false, false},
		{"failure-and-local", [2]int{503, 0}, [2]error{nil, localProbeError(errors.New("local"))}, false, true},
		{"local-and-success", [2]int{0, 204}, [2]error{localProbeError(errors.New("local")), nil}, true, false},
		{"both-local", [2]int{0, 0}, [2]error{localProbeError(errors.New("local")), localProbeError(errors.New("local"))}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe := func(_ context.Context, _ int, u string, _ time.Duration, _ *x509.CertPool, _, _ string) (int, error) {
				if u == "one" {
					return tt.codes[0], tt.errs[0]
				}
				return tt.codes[1], tt.errs[1]
			}
			code, err, unknown, results := dualHTTPProbe(context.Background(), 0, [2]string{"one", "two"}, time.Second, nil, "", "", false, probe)
			if (err == nil) != tt.ok || unknown != tt.unknown || len(results) != 2 || (tt.ok && code < 200) {
				t.Fatalf("code=%d err=%v unknown=%v results=%+v", code, err, unknown, results)
			}
		})
	}
}
func TestDualProbeConcurrentAndEarlyCancel(t *testing.T) {
	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 1)
	probe := func(ctx context.Context, _ int, u string, _ time.Duration, _ *x509.CertPool, _, _ string) (int, error) {
		started <- struct{}{}
		if u == "success" {
			<-started
			<-started
			return 204, nil
		}
		<-ctx.Done()
		stopped <- struct{}{}
		return 0, ctx.Err()
	}
	t0 := time.Now()
	code, err, unknown, _ := dualHTTPProbe(context.Background(), 0, [2]string{"success", "slow"}, time.Second, nil, "", "", true, probe)
	if code != 204 || err != nil || unknown || time.Since(t0) > 500*time.Millisecond {
		t.Fatalf("slow early success: %d %v %v", code, err, unknown)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("slow probe not cancelled")
	}
}
func TestDualProbeWaitsForBothOnManual(t *testing.T) {
	probe := func(_ context.Context, _ int, u string, _ time.Duration, _ *x509.CertPool, _, _ string) (int, error) {
		if u == "slow" {
			time.Sleep(70 * time.Millisecond)
		}
		return 204, nil
	}
	t0 := time.Now()
	_, err, unknown, results := dualHTTPProbe(context.Background(), 0, [2]string{"fast", "slow"}, time.Second, nil, "", "", false, probe)
	if err != nil || unknown || len(results) != 2 || time.Since(t0) < 60*time.Millisecond {
		t.Fatal("manual must report both results", err, unknown, results)
	}
}
func TestSecondURLMigrationAndJournalSignature(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	oldURL := "https://www.gstatic.com/generate_204"
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"testUrl":"`+oldURL+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Snapshot()
	if got.TestURL != oldURL || got.TestURL2 != defaultSecondTestURL {
		t.Fatalf("migration changed addresses %#v", got)
	}
	in := ManagedInbound{ID: "i", Target: "p"}
	profiles := []Profile{{ID: "p", Enabled: true}}
	old := got
	old.TestURL2 = ""
	a, e := tunRecoverySignature(in, old, profiles)
	if e != nil {
		t.Fatal(e)
	}
	b, e := tunRecoverySignature(in, got, profiles)
	if e != nil || a != b {
		t.Fatalf("legacy journal not preserved %v", e)
	}
	got.TestURL2 = "https://example.org/alternate"
	c, e := tunRecoverySignature(in, got, profiles)
	if e != nil || c == a {
		t.Fatal("custom second URL not bound to journal", e)
	}
}
func TestTwoURLLocalHTTPFixtures(t *testing.T) {
	a := httptest.NewServer(nil)
	defer a.Close()
	b := httptest.NewServer(nil)
	defer b.Close()
	if validateTestURL(a.URL) != nil || validateTestURL(b.URL) != nil || a.URL == b.URL {
		t.Fatal("fixtures")
	}
}

func TestDuplicateAndInvalidURLPairs(t *testing.T) {
	cases := []Settings{
		{TestURL: "https://example.com/check", TestURL2: "https://example.com/check"},
		{TestURL: "https://example.com/check", TestURL2: "file:///etc/passwd"},
		{TestURL: "ftp://invalid", TestURL2: "https://example.com/check"},
	}
	for _, s := range cases {
		if _, err := testURLPair(s); err == nil {
			t.Fatalf("accepted invalid pair %+v", s)
		}
	}
	valid := Settings{TestURL: "https://www.gstatic.com/generate_204"}
	got, err := testURLPair(valid)
	if err != nil || got[0] == got[1] {
		t.Fatalf("fallback %v %v", got, err)
	}
}

func TestGstaticMigration326JournalCompatibility(t *testing.T) {
	dir := t.TempDir()
	oldURL := "https://gstatic.com/generate_204"
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"testUrl":"`+oldURL+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	s, _ := store.Snapshot()
	if s.TestURL != oldURL || s.TestURL2 != defaultSecondTestURL {
		t.Fatalf("migration: %#v", s)
	}
	in := ManagedInbound{ID: "i", Target: "p"}
	profiles := []Profile{{ID: "p", Enabled: true}}
	old := s
	old.TestURL2 = legacyGoogleURL326
	a, e := tunRecoverySignature(in, old, profiles)
	if e != nil {
		t.Fatal(e)
	}
	b, e := tunRecoverySignature(in, s, profiles)
	if e != nil || a == b {
		t.Fatalf("new endpoint must bind to the new journal: %v", e)
	}
	matched, e := tunRecoverySignatureMatches(in, s, profiles, a)
	if e != nil || !matched {
		t.Fatalf("previous journal incompatible: %v", e)
	}
	matched, e = tunRecoverySignatureMatches(in, s, profiles, b)
	if e != nil || !matched {
		t.Fatalf("3.2.6 custom endpoint journal incompatible: %v", e)
	}
	s.TestURL2 = "https://example.org/check"
	c, e := tunRecoverySignature(in, s, profiles)
	if e != nil || c == a {
		t.Fatal("custom endpoint not bound", e)
	}
}
