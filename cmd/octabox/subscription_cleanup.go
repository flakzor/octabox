package main

import (
	"fmt"
	"net/http"
	"time"
)

type cleanupItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason,omitempty"`
}
type subscriptionCleanupPreview struct {
	Baseline string
	IDs      []string
	Expires  time.Time
}

// Re-fetch before every cleanup, without mutating profiles or applying feed changes.
func (a *App) previewSubscriptionCleanup(w http.ResponseWriter, r *http.Request) {
	a.subscriptionMu.Lock()
	a.subscriptionCleanupGeneration++
	generation := a.subscriptionCleanupGeneration
	a.subscriptionCleanupPreviews = nil
	a.subscriptionMu.Unlock()
	var b struct {
		ID string `json:"id"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	s, old := a.store.Snapshot()
	sub := Subscription{}
	for _, v := range s.Subscriptions {
		if v.ID == b.ID {
			sub = v
			break
		}
	}
	if sub.ID == "" {
		writeError(w, 404, "подписка не найдена")
		return
	}
	fetch := a.subscriptionFetch
	if fetch == nil {
		fetch = fetchSubscription
	}
	data, err := fetch(r.Context(), sub.URL)
	if err != nil {
		writeError(w, 400, "очистка недоступна: "+err.Error())
		return
	}
	lines, err := decodeSubscription(data)
	if err != nil {
		writeError(w, 400, "очистка недоступна: "+err.Error())
		return
	}
	_, fresh, items, err := makeSubscriptionPlan(cloneJSON(s), old, sub, lines)
	if err != nil {
		writeError(w, 400, "очистка недоступна: "+err.Error())
		return
	}
	for _, item := range items {
		if item.Action == "unsupported" || item.Action == "invalid" || item.Action == "ambiguous" {
			writeError(w, 400, "очистка недоступна: подписка содержит неподдерживаемые, ошибочные или неоднозначные записи; выходы не изменены")
			return
		}
	}
	currentlyMissing := map[string]bool{}
	for _, p := range fresh {
		if p.SubscriptionID == sub.ID && p.SubscriptionMissing {
			currentlyMissing[p.ID] = true
		}
	}
	candidates := []cleanupItem{}
	blocked := []cleanupItem{}
	ids := []string{}
	for _, p := range old {
		if p.SubscriptionID != sub.ID || !p.SubscriptionMissing || !currentlyMissing[p.ID] {
			continue
		}
		item := cleanupItem{ID: p.ID, Name: p.Name}
		if deps := profileDependents(s, p.ID, false); len(deps) > 0 {
			item.Reason = "Используется входом или группой"
			blocked = append(blocked, item)
			continue
		}
		if p.SubscriptionSourceHash == "" || protocolHash(p) != p.SubscriptionSourceHash {
			item.Reason = "Профиль изменён вручную"
			blocked = append(blocked, item)
			continue
		}
		candidates = append(candidates, item)
		ids = append(ids, p.ID)
	}
	token := ""
	if len(ids) > 0 {
		token = newID() + newID()
		a.subscriptionMu.Lock()
		if generation != a.subscriptionCleanupGeneration {
			a.subscriptionMu.Unlock()
			writeError(w, 409, "проверка устарела; повторите очистку")
			return
		}
		if a.subscriptionCleanupPreviews == nil {
			a.subscriptionCleanupPreviews = map[string]subscriptionCleanupPreview{}
		}
		for k, v := range a.subscriptionCleanupPreviews {
			if time.Now().After(v.Expires) {
				delete(a.subscriptionCleanupPreviews, k)
			}
		}
		if len(a.subscriptionCleanupPreviews) >= 3 {
			var oldest string
			var expiry time.Time
			for k, v := range a.subscriptionCleanupPreviews {
				if oldest == "" || v.Expires.Before(expiry) {
					oldest = k
					expiry = v.Expires
				}
			}
			delete(a.subscriptionCleanupPreviews, oldest)
		}
		a.subscriptionCleanupPreviews[token] = subscriptionCleanupPreview{Baseline: subscriptionBaseline(s, old), IDs: ids, Expires: time.Now().Add(5 * time.Minute)}
		a.subscriptionMu.Unlock()
	}
	writeJSON(w, 200, map[string]interface{}{"token": token, "candidates": candidates, "blocked": blocked})
}
func (a *App) applySubscriptionCleanup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	a.subscriptionMu.Lock()
	plan, ok := a.subscriptionCleanupPreviews[b.Token]
	delete(a.subscriptionCleanupPreviews, b.Token)
	a.subscriptionMu.Unlock()
	if !ok || time.Now().After(plan.Expires) {
		writeError(w, 409, "проверка устарела; повторите очистку")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s, old := a.store.Snapshot()
	if subscriptionBaseline(s, old) != plan.Baseline {
		writeError(w, 409, "настройки изменились; повторите очистку")
		return
	}
	ids := map[string]bool{}
	for _, id := range plan.IDs {
		ids[id] = true
	}
	next := make([]Profile, 0, len(old))
	removed := 0
	for _, p := range old {
		if !ids[p.ID] {
			next = append(next, p)
			continue
		}
		if !p.SubscriptionMissing || len(profileDependents(s, p.ID, false)) > 0 {
			writeError(w, 409, "профиль изменился или используется; повторите проверку")
			return
		}
		removed++
	}
	if removed != len(ids) || removed == 0 {
		writeError(w, 409, "список выходов изменился; повторите проверку")
		return
	}
	if err := validateGroups(s, next); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	running, _, _, _ := coreRunner.Running()
	activeS, activeP := coreRunner.activeSnapshot()
	restarted := false
	if running && !sameEffectiveCore(activeS, activeP, s, next) {
		if err := coreRunner.Restart(s, next); err != nil {
			writeError(w, 400, "не удалось применить конфигурацию: "+err.Error())
			return
		}
		restarted = true
	} else if !running {
		if err := checkCandidate(s, next); err != nil {
			writeError(w, 400, "проверка конфигурации: "+err.Error())
			return
		}
	}
	if err := a.store.replaceBackup(s, next); err != nil {
		if restarted {
			if e := coreRunner.Restart(activeS, activeP); e != nil {
				writeError(w, 500, fmt.Sprintf("ошибка сохранения; не удалось восстановить ядро: %v", e))
				return
			}
		}
		writeError(w, 500, "ошибка сохранения; выходы не удалены")
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "removed": removed, "restarted": restarted})
}
