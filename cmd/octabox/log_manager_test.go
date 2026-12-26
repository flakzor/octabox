package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testLogSettings(t *testing.T) Settings {
	t.Helper()
	s := DefaultSettings()
	s.LogFile = filepath.Join(t.TempDir(), "panel.log")
	s.LogMaxSizeMB = 1
	s.LogMaxFiles = 3
	return s
}
func TestLogRotateRetentionAndDisable(t *testing.T) {
	s := testLogSettings(t)
	m := newLogManager(s)
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	for i := 0; i < 4; i++ {
		if _, e := m.Write(chunk); e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 3; i++ {
		p := s.LogFile
		if i > 0 {
			p = fmt.Sprintf("%s.%d", p, i)
		}
		st, e := os.Stat(p)
		if e != nil || st.Size() != 1<<20 {
			t.Fatal(i, st, e)
		}
	}
	if _, e := os.Stat(s.LogFile + ".3"); !os.IsNotExist(e) {
		t.Fatal("extra archive")
	}
	before, _ := os.ReadFile(s.LogFile)
	s.LogLevel = "none"
	m.Configure(s)
	m.Write([]byte("disabled log entry"))
	after, _ := os.ReadFile(s.LogFile)
	if !bytes.Equal(before, after) {
		t.Fatal("none wrote to log")
	}
	// A smaller file-count setting removes the oldest files without clearing new ones.
	s.LogMaxFiles = 1
	m.Configure(s)
	if _, e := os.Stat(s.LogFile + ".1"); !os.IsNotExist(e) {
		t.Fatal("old archive retained")
	}
	if e := m.Clear(); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(s.LogFile)
	if e != nil || st.Size() != 0 {
		t.Fatal(st, e)
	}
}
func TestLogRetainTailAndSymlinkSafety(t *testing.T) {
	s := testLogSettings(t)
	data := append(bytes.Repeat([]byte("a"), 1<<20), bytes.Repeat([]byte("z"), 1<<20)...)
	os.WriteFile(s.LogFile, data, 0600)
	os.WriteFile(s.LogFile+".1", data, 0600)
	m := newLogManager(s)
	for _, p := range []string{s.LogFile, s.LogFile + ".1"} {
		got, e := os.ReadFile(p)
		if e != nil || len(got) != 1<<20 || got[0] != 'z' {
			t.Fatal(p, len(got), e)
		}
	}
	os.Remove(s.LogFile)
	victim := filepath.Join(filepath.Dir(s.LogFile), "other")
	os.WriteFile(victim, []byte("keep"), 0600)
	os.Symlink(victim, s.LogFile)
	m.Configure(s)
	m.Write([]byte("danger"))
	if m.Error() == "" {
		t.Fatal("symlink failure not shown")
	}
	if e := m.Clear(); e == nil {
		t.Fatal("clear followed symlink")
	}
	got, _ := os.ReadFile(victim)
	if string(got) != "keep" {
		t.Fatal("victim modified")
	}
}
func TestLogClearConcurrency(t *testing.T) {
	s := testLogSettings(t)
	m := newLogManager(s)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				m.Write([]byte("record\n"))
			}
		}()
	}
	for i := 0; i < 50; i++ {
		if e := m.Clear(); e != nil {
			t.Fatal(e)
		}
	}
	wg.Wait()
	if m.Error() != "" {
		t.Fatal(m.Error())
	}
}
func TestClearLogsHandlerSecurityAndScope(t *testing.T) {
	s := testLogSettings(t)
	store := NewStore(filepath.Dir(s.LogFile))
	if e := store.UpdateSettings(func(v *Settings) { *v = s }); e != nil {
		t.Fatal(e)
	}
	m := newLogManager(s)
	a := &App{store: store, logger: m}
	m.Write([]byte("content"))
	os.WriteFile(s.LogFile+".2", []byte("old"), 0600)
	other := filepath.Join(filepath.Dir(s.LogFile), "octabox-uninstall-error.log")
	os.WriteFile(other, []byte("retain"), 0600)
	req := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://router:9090/api/logs/clear", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		a.clearLogs(w, r)
		return w
	}
	if w := req("http://evil"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := req("http://router:9090"); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if data, _ := os.ReadFile(other); string(data) != "retain" {
		t.Fatal("uninstall log removed")
	}
	if st, _ := os.Stat(s.LogFile); st.Size() != 0 {
		t.Fatal("not cleared")
	}
	if _, e := os.Stat(s.LogFile + ".2"); !os.IsNotExist(e) {
		t.Fatal("archive still exists")
	}
}
func TestNoneConfigAndSettingsValidation(t *testing.T) {
	s := testLogSettings(t)
	s.LogLevel = "none"
	s.Inbounds = []ManagedInbound{}
	cfg, e := buildConfig(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	logCfg := cfg["log"].(map[string]interface{})
	if logCfg["disabled"] != true || logCfg["level"] != nil {
		t.Fatal(logCfg)
	}
	if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
		s.CorePath = core
		s.ConfigDir = t.TempDir()
		if e := checkCandidate(s, nil); e != nil {
			t.Fatal(e)
		}
	}
	store := NewStore(filepath.Dir(s.LogFile))
	a := &App{store: store}
	s.LogMaxFiles = 11
	b, _ := json.Marshal(s)
	w := httptest.NewRecorder()
	a.updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestLogLevelCanBeDisabledWhileCoreStopped(t *testing.T) {
	s := testLogSettings(t)
	s.CorePath = "/not-present"
	store := NewStore(filepath.Dir(s.LogFile))
	if e := store.UpdateSettings(func(v *Settings) { *v = s }); e != nil {
		t.Fatal(e)
	}
	m := newLogManager(s)
	a := &App{store: store, logger: m}
	s.LogLevel = "none"
	b, _ := json.Marshal(s)
	w := httptest.NewRecorder()
	a.updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	got, _ := store.Snapshot()
	if got.LogLevel != "none" {
		t.Fatal(got.LogLevel)
	}
	m.Write([]byte("discarded"))
	if _, e := os.Stat(s.LogFile); !os.IsNotExist(e) {
		t.Fatal("none wrote file", e)
	}
}
