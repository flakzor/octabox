package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type backupData struct {
	Version  string     `json:"version"`
	Settings *Settings  `json:"settings"`
	Profiles *[]Profile `json:"profiles"`
}

// replaceBackup experimentally journals both previous files before replacing either.
func (s *Store) replaceBackup(settings Settings, profiles []Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pairLock, err := lockPairTransaction(s.dir)
	if err != nil {
		return err
	}
	defer pairLock.Close()
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	settingsPath := filepath.Join(s.dir, "settings.json")
	profilesPath := filepath.Join(s.dir, "profiles.json")
	oldS, err := pairImageRead(settingsPath)
	if err != nil {
		return err
	}
	oldP, err := pairImageRead(profilesPath)
	if err != nil {
		return err
	}
	sb, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	pb, err := json.MarshalIndent(profiles, "", "  ")
	if err != nil {
		return err
	}
	if err = savePairJournal(s.dir, pairUndo{Version: 1, Settings: oldS, Profiles: oldP}); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if e := recoverPairJournal(s.dir); e != nil {
			return fmt.Errorf("%v; откат: %w", cause, e)
		}
		return cause
	}
	if err = atomicWrite(settingsPath, append(sb, '\n'), 0600); err != nil {
		return rollback(err)
	}
	if err = atomicWrite(profilesPath, append(pb, '\n'), 0600); err != nil {
		return rollback(err)
	}
	if err = syncConfigDir(s.dir); err != nil {
		return rollback(err)
	}
	if err = os.Remove(filepath.Join(s.dir, pairJournalName)); err != nil {
		return rollback(err)
	}
	// Both new files were synced before unlink. A lost unlink replays the old pair.
	if err = syncConfigDir(s.dir); err != nil {
		log.Printf("предупреждение синхронизации каталога после сохранения: %v", err)
	}
	s.Settings = cloneJSON(settings)
	s.Profiles = cloneJSON(profiles)
	return nil
}

func (a *App) restoreBackup(w http.ResponseWriter, r *http.Request) {
	var input backupData
	if err := decodeBody(r, &input); err != nil || input.Settings == nil || input.Profiles == nil {
		writeError(w, 400, "Некорректная резервная копия: требуются settings и profiles")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	current, previousProfiles := a.store.Snapshot()
	next := *input.Settings
	profiles := *input.Profiles
	if _, err := normalizeClientNetworks(next.PanelDisplay.ClientNetworks); err != nil {
		writeError(w, 400, "Некорректные сети клиентов: "+err.Error())
		return
	}
	if err := validateClientRecords(next.PanelDisplay.Clients); err != nil {
		writeError(w, 400, "Клиенты: "+err.Error())
		return
	}
	if len(profiles) > 1000 || len(next.Inbounds) > 1000 {
		writeError(w, 400, "Слишком много профилей или входов")
		return
	}
	// Preserve machine-specific paths, web access and token. Restore never changes
	// the authentication database or executes a path from an uploaded file.
	next.CorePath = current.CorePath
	next.ConfigDir = current.ConfigDir
	next.LogFile = current.LogFile
	next.CorePidFile = current.CorePidFile
	next.WebListen = current.WebListen
	next.WebAllowedHosts = current.WebAllowedHosts
	next.WebAllowedSubnets = current.WebAllowedSubnets
	next.WebToken = ""
	if _, _, err := logParameters(next); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	switch next.LogLevel {
	case "none", "trace", "debug", "info", "warn", "error", "fatal", "panic":
	default:
		writeError(w, 400, "Недопустимый уровень журнала")
		return
	}
	if font, ok := normalizeUIFont(next.UIFont); ok {
		next.UIFont = font
	} else {
		writeError(w, 400, "Недопустимый шрифт интерфейса")
		return
	}
	seen := map[string]bool{}
	for _, p := range profiles {
		if p.ID == "" || seen[p.ID] {
			writeError(w, 400, "Отсутствует или повторяется ID профиля")
			return
		}
		seen[p.ID] = true
		if err := validateProfileInput(p); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		if _, err := buildOutbound(p); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	if err := validateOutboundMonitoring(next, profiles); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if err := validateGroups(next, profiles); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if err := validatePlatformInbounds(next); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	seen = map[string]bool{}
	for _, in := range effectiveInbounds(next) {
		if in.ID == "" || seen[in.ID] {
			writeError(w, 400, "Отсутствует или повторяется ID входа")
			return
		}
		seen[in.ID] = true
		if strings.HasPrefix(in.Target, "group:") && !groupExists(next, in.Target) {
			writeError(w, 400, "Вход ссылается на отсутствующую группу")
			return
		}
	}
	if err := checkCandidate(next, profiles); err != nil {
		writeError(w, 400, "Проверка копии: "+err.Error())
		return
	}
	running, _, _, _ := coreRunner.Running()
	activeS, activeP := coreRunner.activeSnapshot()
	if r.URL.Query().Get("preview") == "1" {
		writeJSON(w, 200, map[string]interface{}{"profiles": len(profiles), "inbounds": len(effectiveInbounds(next)), "running": running, "version": input.Version})
		return
	}
	if running {
		if err := coreRunner.Restart(next, profiles); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	if err := a.store.replaceBackup(next, profiles); err != nil {
		if running {
			if rollback := coreRunner.Restart(activeS, activeP); rollback != nil {
				writeError(w, 500, fmt.Sprintf("Ошибка записи: %v; откат ядра: %v", err, rollback))
				return
			}
		}
		writeError(w, 500, err.Error())
		return
	}
	_ = previousProfiles
	coreRunner.SetLogPath(next.LogFile)
	if a.logger != nil {
		a.logger.Configure(next)
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "running": running})
}
