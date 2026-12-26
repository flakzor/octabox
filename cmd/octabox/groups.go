package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var groupIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func groupExists(s Settings, target string) bool {
	for _, g := range s.Groups {
		if target == "group:"+g.ID {
			return true
		}
	}
	return false
}
func validateGroups(s Settings, profiles []Profile) error {
	if len(s.Groups) > 100 {
		return fmt.Errorf("слишком много групп")
	}
	seen := map[string]bool{}
	for _, g := range s.Groups {
		if !groupIDPattern.MatchString(g.ID) || seen[g.ID] {
			return fmt.Errorf("некорректный или повторный ID группы")
		}
		seen[g.ID] = true
		if strings.TrimSpace(g.Name) == "" || len(g.Name) > 160 {
			return fmt.Errorf("укажите название группы (до 160 байт)")
		}
		if len(g.Profiles) < 1 || len(g.Profiles) > 100 {
			return fmt.Errorf("группа %q: выберите от 1 до 100 профилей", g.Name)
		}
		if g.Type != "" && g.Type != "fallback" && g.Type != "urltest" {
			return fmt.Errorf("группа %q: неизвестный тип", g.Name)
		}
		if g.Type == "urltest" {
			if g.URL != "" {
				if err := validateTestURL(g.URL); err != nil {
					return fmt.Errorf("группа %q: %w", g.Name, err)
				}
			}
			interval := 3 * time.Minute
			if g.Interval != "" {
				d, err := time.ParseDuration(g.Interval)
				if err != nil || d < 10*time.Second || d > 30*time.Minute {
					return fmt.Errorf("группа %q: интервал URLTest от 10s до 30m", g.Name)
				}
				interval = d
			}
			idle := 30 * time.Minute
			if g.IdleTimeout != "" {
				d, err := time.ParseDuration(g.IdleTimeout)
				if err != nil || d < 10*time.Second || d > 24*time.Hour {
					return fmt.Errorf("группа %q: время простоя URLTest от 10s до 24h", g.Name)
				}
				idle = d
			}
			if interval > idle {
				return fmt.Errorf("группа %q: время простоя URLTest должно быть не меньше интервала проверки", g.Name)
			}
		} else if g.URL != "" || g.Interval != "" || g.Tolerance != 0 || g.IdleTimeout != "" || g.InterruptExistConnections {
			return fmt.Errorf("группа %q: параметры проверки относятся только к URLTest", g.Name)
		}
		if g.BlacklistTimeout != "" {
			d, e := time.ParseDuration(g.BlacklistTimeout)
			if e != nil || d < time.Second || d > 24*time.Hour {
				return fmt.Errorf("группа %q: интервал от 1s до 24h", g.Name)
			}
		}
		members := map[string]bool{}
		for _, id := range g.Profiles {
			p, ok := findProfile(profiles, id)
			if !ok || !p.Enabled || members[id] {
				return fmt.Errorf("группа %q: профиль отсутствует, выключен или повторяется", g.Name)
			}
			members[id] = true
		}
	}
	return nil
}
