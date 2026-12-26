package main

import (
	"net/http"
)

// Panel-only settings never alter or restart the proxy core. Each request
// updates a single field, preserving simultaneous changes to other fields.
func (a *App) updatePanelDisplay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientNetworks    *[]string `json:"clientNetworks"`
		GeoAutoDisabled   *bool     `json:"geoAutoDisabled"`
		HideConnections   *bool     `json:"hideConnections"`
		ProfileOrder      *[]string `json:"profileOrder"`
		InboundOrder      *[]string `json:"inboundOrder"`
		RouteOrder        *[]string `json:"routeOrder"`
		GroupOrder        *[]string `json:"groupOrder"`
		SubscriptionOrder *[]string `json:"subscriptionOrder"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, 400, "некорректный JSON")
		return
	}
	count := 0
	if req.ClientNetworks != nil {
		count++
	}
	if req.GeoAutoDisabled != nil {
		count++
	}
	if req.HideConnections != nil {
		count++
	}
	if req.ProfileOrder != nil {
		count++
	}
	if req.InboundOrder != nil {
		count++
	}
	if req.RouteOrder != nil {
		count++
	}
	if req.GroupOrder != nil {
		count++
	}
	if req.SubscriptionOrder != nil {
		count++
	}
	if count != 1 {
		writeError(w, 400, "укажите одно поле")
		return
	}
	var normalized []string
	if req.ClientNetworks != nil {
		var err error
		normalized, err = normalizeClientNetworks(*req.ClientNetworks)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	settings, profiles := a.store.Snapshot()
	if req.ProfileOrder != nil || req.InboundOrder != nil || req.RouteOrder != nil || req.GroupOrder != nil || req.SubscriptionOrder != nil {
		var ids []string
		valid := map[string]bool{}
		if req.ProfileOrder != nil {
			ids = *req.ProfileOrder
			for _, p := range profiles {
				valid[p.ID] = true
			}
		} else if req.InboundOrder != nil {
			ids = *req.InboundOrder
			for _, v := range effectiveInbounds(settings) {
				valid[v.ID] = true
			}
		} else if req.RouteOrder != nil {
			ids = *req.RouteOrder
			for _, v := range effectiveInbounds(settings) {
				valid[v.ID] = true
			}
		}
		if req.GroupOrder != nil {
			ids = *req.GroupOrder
			for _, v := range settings.Groups {
				valid[v.ID] = true
			}
		}
		if req.SubscriptionOrder != nil {
			ids = *req.SubscriptionOrder
			for _, v := range settings.Subscriptions {
				valid[v.ID] = true
			}
		}
		if len(ids) != len(valid) || len(ids) > 5000 {
			writeError(w, 400, "список изменился; обновите страницу")
			return
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !valid[id] || seen[id] {
				writeError(w, 400, "неверный порядок карточек")
				return
			}
			seen[id] = true
		}
	}
	err := a.store.UpdateSettings(func(s *Settings) {
		if req.ClientNetworks != nil {
			s.PanelDisplay.ClientNetworks = normalized
		}
		if req.GeoAutoDisabled != nil {
			s.PanelDisplay.GeoAutoDisabled = *req.GeoAutoDisabled
		}
		if req.HideConnections != nil {
			s.PanelDisplay.HideConnections = *req.HideConnections
		}
		if req.ProfileOrder != nil {
			s.PanelDisplay.ProfileOrder = append([]string(nil), (*req.ProfileOrder)...)
		}
		if req.InboundOrder != nil {
			s.PanelDisplay.InboundOrder = append([]string(nil), (*req.InboundOrder)...)
		}
		if req.RouteOrder != nil {
			s.PanelDisplay.RouteOrder = append([]string(nil), (*req.RouteOrder)...)
		}
		if req.GroupOrder != nil {
			s.PanelDisplay.GroupOrder = append([]string(nil), (*req.GroupOrder)...)
		}
		if req.SubscriptionOrder != nil {
			s.PanelDisplay.SubscriptionOrder = append([]string(nil), (*req.SubscriptionOrder)...)
		}
	})
	if err != nil {
		writeError(w, 500, "не удалось сохранить настройки панели")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
