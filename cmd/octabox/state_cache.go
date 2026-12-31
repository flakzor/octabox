package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"
)

type warningEntry struct {
	key      [32]byte
	warnings []string
}

func (a *App) populateWarnings(profiles []Profile) {
	a.warningMu.Lock()
	defer a.warningMu.Unlock()
	if a.warningCache == nil {
		a.warningCache = make(map[string]warningEntry)
	}
	live := make(map[string]bool, len(profiles))
	for i := range profiles {
		p := &profiles[i]
		p.Warnings = nil
		raw, err := json.Marshal(p)
		if err != nil {
			continue
		}
		key := sha256.Sum256(raw)
		live[p.ID] = true
		entry, ok := a.warningCache[p.ID]
		if !ok || entry.key != key {
			warnings := profileWarnings(*p)
			if _, err := buildOutbound(*p); err != nil {
				warnings = append(warnings, err.Error())
			}
			entry = warningEntry{key: key, warnings: append([]string(nil), warnings...)}
			a.warningCache[p.ID] = entry
		}
		p.Warnings = append([]string(nil), entry.warnings...)
	}
	for id := range a.warningCache {
		if !live[id] {
			delete(a.warningCache, id)
		}
	}
}

func (a *App) testStatus(w http.ResponseWriter, _ *http.Request) {
	running, seconds := a.testLimit.status(time.Now())
	writeJSON(w, 200, map[string]interface{}{"testInProgress": running, "testCooldownSeconds": seconds})
}

// Coalesce closely spaced status requests across tabs. Key includes saved
// inbound settings and core process identity so mutations or restarts cannot
// return a cached result for an old process. The cache holds no credentials.
func (a *App) cachedInboundStatus(w http.ResponseWriter, r *http.Request) {
	a.inboundCacheMu.Lock()
	defer a.inboundCacheMu.Unlock()
	settings := a.store.settingsSnapshot()
	running, pid, started, _ := coreRunner.Running()
	keyJSON, _ := json.Marshal(struct {
		Inbounds []ManagedInbound
		Running  bool
		PID      int
		Started  time.Time
	}{effectiveInbounds(settings), running, pid, started})
	key := sha256.Sum256(keyJSON)
	now := time.Now()
	if a.inboundCacheData != nil && a.inboundCacheKey == key && now.Sub(a.inboundCacheAt) < time.Second {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(a.inboundCacheData)
		return
	}
	rec := httptest.NewRecorder()
	a.inboundStatus(rec, r)
	if rec.Code == http.StatusOK {
		// Do not cache if the process changed during collection.
		run2, pid2, start2, _ := coreRunner.Running()
		if running == run2 && pid == pid2 && started.Equal(start2) {
			a.inboundCacheKey = key
			a.inboundCacheAt = time.Now()
			a.inboundCacheData = append([]byte(nil), rec.Body.Bytes()...)
		}
	}
	for k, values := range rec.Header() {
		for _, v := range values {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}
