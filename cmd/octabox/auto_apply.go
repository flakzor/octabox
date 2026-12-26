package main

import (
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strings"
)

// Only skip a restart when the actual effective configuration and runtime paths match.
func sameEffectiveCore(a Settings, ap []Profile, b Settings, bp []Profile) bool {
	if a.CorePath != b.CorePath || a.ConfigDir != b.ConfigDir || a.LogFile != b.LogFile || a.CorePidFile != b.CorePidFile {
		return false
	}
	ac, ae := buildConfig(a, ap)
	bc, be := buildConfig(b, bp)
	return ae == nil && be == nil && reflect.DeepEqual(ac, bc)
}

// Mutations are serialized by App.settingsMu, including core start/stop.
func profileDependents(s Settings, id string, enabledOnly bool) []string {
	var names []string
	for _, g := range s.Groups {
		for _, member := range g.Profiles {
			if member == id {
				names = append(names, "группа «"+g.Name+"»")
			}
		}
	}
	for _, in := range effectiveInbounds(s) {
		if in.Target == id && (!enabledOnly || in.Enabled) {
			name := in.Name
			if name == "" {
				name = in.ID
			}
			names = append(names, name)
		}
	}
	return names
}

func (a *App) saveProfileApplied(p *Profile, apply bool) error {
	s, old := a.store.Snapshot()
	if previous, ok := findProfile(old, p.ID); ok && previous.Enabled && !p.Enabled {
		if names := profileDependents(s, p.ID, true); len(names) > 0 {
			return fmt.Errorf("outbound используется включёнными inbound: %s; сначала выключите или перепривяжите их", strings.Join(names, ", "))
		}
	}
	if !apply {
		return a.store.UpsertProfile(p)
	}
	next := cloneJSON(old)
	found := false
	for i := range next {
		if next[i].ID == p.ID {
			next[i] = cloneJSON(*p)
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("профиль не найден")
	}
	running, _, _, _ := coreRunner.Running()
	activeSettings, activeProfiles := coreRunner.activeSnapshot()
	restarted := false
	if running {
		if !sameEffectiveCore(activeSettings, activeProfiles, s, next) {
			if err := coreRunner.Restart(s, next); err != nil {
				return err
			}
			restarted = true
		}
	} else {
		if err := checkCandidate(s, next); err != nil {
			return err
		}
	}
	if err := a.store.UpsertProfile(p); err != nil {
		if restarted {
			if restore := coreRunner.Restart(activeSettings, activeProfiles); restore != nil {
				return fmt.Errorf("ошибка сохранения: %v; не удалось восстановить прежнее ядро: %v", err, restore)
			}
		}
		return fmt.Errorf("ошибка сохранения: %v", err)
	}
	return nil
}

func (a *App) deleteProfileApplied(id string, apply bool) error {
	s, old := a.store.Snapshot()
	if names := profileDependents(s, id, false); len(names) > 0 {
		return fmt.Errorf("outbound используется inbound: %s; сначала перепривяжите их", strings.Join(names, ", "))
	}
	next := make([]Profile, 0, len(old))
	found := false
	for _, p := range old {
		if p.ID == id {
			found = true
		} else {
			next = append(next, p)
		}
	}
	if !found {
		return fmt.Errorf("профиль не найден")
	}
	running, _, _, _ := coreRunner.Running()
	activeSettings, activeProfiles := coreRunner.activeSnapshot()
	restarted := false
	if apply {
		if running {
			if !sameEffectiveCore(activeSettings, activeProfiles, s, next) {
				if err := coreRunner.Restart(s, next); err != nil {
					return err
				}
				restarted = true
			}
		} else {
			if err := checkCandidate(s, next); err != nil {
				return err
			}
		}
	}
	if err := a.store.DeleteProfile(id); err != nil {
		if restarted {
			if restore := coreRunner.Restart(activeSettings, activeProfiles); restore != nil {
				return fmt.Errorf("ошибка сохранения: %v; не удалось восстановить прежнее ядро: %v", err, restore)
			}
		}
		return err
	}
	return nil
}

func (a *App) inboundAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string `json:"id"`
		Action  string `json:"action"`
		Enabled bool   `json:"enabled"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, 400, "некорректный JSON")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	settings, profiles := a.store.Snapshot()
	next := cloneJSON(settings)
	next.Inbounds = cloneJSON(effectiveInbounds(settings))
	found := false
	for i := range next.Inbounds {
		if next.Inbounds[i].ID == body.ID {
			found = true
			switch body.Action {
			case "delete":
				next.Inbounds = append(next.Inbounds[:i], next.Inbounds[i+1:]...)
			case "set-enabled":
				next.Inbounds[i].Enabled = body.Enabled
			default:
				writeError(w, 400, "неизвестное действие")
				return
			}
			break
		}
	}
	if !found {
		writeError(w, 404, "inbound не найден")
		return
	}
	running, _, _, _ := coreRunner.Running()
	activeSettings, activeProfiles := coreRunner.activeSnapshot()
	if running {
		if err := coreRunner.Restart(next, profiles); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	} else {
		if err := checkCandidate(next, profiles); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	if err := a.store.UpdateSettings(func(s *Settings) { *s = next }); err != nil {
		if running {
			if restore := coreRunner.Restart(activeSettings, activeProfiles); restore != nil {
				writeError(w, 500, fmt.Sprintf("ошибка сохранения: %v; не удалось восстановить прежнее ядро: %v", err, restore))
				return
			}
		}
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "running": running})
}

// runPendingAutostart uses the same lock as user mutations and service actions.
// Stop/start/restart cancel a pending automatic start; settings are read only
// after acquiring the lock, so a committed change cannot be overwritten by a
// stale startup snapshot.
func (a *App) runPendingAutostart() {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if !a.autostartPending {
		return
	}
	a.autostartPending = false
	settings, profiles := a.store.Snapshot()
	if !settings.AutoStart {
		return
	}
	if err := coreRunner.Start(settings, profiles); err != nil {
		log.Printf("автозапуск ядра: %v", err)
	} else if a.tunMonitor != nil {
		go a.tunMonitor.fastStartupReconcile()
		select {
		case a.tunMonitor.wake <- struct{}{}:
		default:
		}
	}
}
