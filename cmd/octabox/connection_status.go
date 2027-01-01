package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// A bounded, authenticated, read-only view of the currently running core.
// It is neither a history nor a replacement for network-interface statistics.
type coreConnection struct {
	ID          string `json:"id"`
	ClientLabel string `json:"clientLabel,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
	CountryName string `json:"countryName,omitempty"`
	Metadata    struct {
		SourceIP        string `json:"sourceIP,omitempty"`
		Network         string `json:"network"`
		Type            string `json:"type"`
		DestinationIP   string `json:"destinationIP"`
		DestinationPort string `json:"destinationPort"`
		Host            string `json:"host"`
	} `json:"metadata"`
	Upload   uint64    `json:"upload"`
	Download uint64    `json:"download"`
	Start    time.Time `json:"start"`
	Chains   []string  `json:"chains"`
}
type connectionSnapshot struct {
	Available   bool               `json:"available"`
	Reason      string             `json:"reason,omitempty"`
	CoreID      string             `json:"coreId,omitempty"`
	Time        time.Time          `json:"time"`
	Upload      uint64             `json:"uploadTotal"`
	Download    uint64             `json:"downloadTotal"`
	Count       int                `json:"count"`
	Truncated   bool               `json:"truncated"`
	Connections []coreConnection   `json:"connections"`
	Inbounds    []connectionEntity `json:"inbounds"`
	Outbounds   []connectionEntity `json:"outbounds"`
}
type connectionEntity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func (a *App) connectionStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, a.readConnectionSnapshot(r.Context()))
}

func (a *App) readConnectionSnapshot(ctx context.Context) connectionSnapshot {
	result := connectionSnapshot{Reason: "unavailable", Time: time.Now(), Connections: []coreConnection{}, Inbounds: []connectionEntity{}, Outbounds: []connectionEntity{}}
	coreRunner.mu.Lock()
	cmd := coreRunner.cmd
	started := coreRunner.startedAt
	controller := coreRunner.groupController
	settings := cloneJSON(coreRunner.activeSettings)
	profiles := cloneJSON(coreRunner.activeProfiles)
	coreRunner.mu.Unlock()
	if cmd == nil {
		result.Reason = "stopped"
		return result
	}
	if controller.addr == "" {
		return result
	}
	client := http.Client{Timeout: 1500 * time.Millisecond, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+controller.addr+"/connections", nil)
	if err != nil {
		return result
	}
	req.Header.Set("Authorization", "Bearer "+controller.secret)
	resp, err := client.Do(req)
	if err != nil {
		return result
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return result
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil || len(body) > 8<<20 {
		result.Reason = "too_large"
		return result
	}
	var raw struct {
		Upload      *uint64         `json:"uploadTotal"`
		Download    *uint64         `json:"downloadTotal"`
		Connections json.RawMessage `json:"connections"`
	}
	if json.Unmarshal(body, &raw) != nil || raw.Upload == nil || raw.Download == nil || raw.Connections == nil {
		return result
	}
	var connections []coreConnection
	if json.Unmarshal(raw.Connections, &connections) != nil {
		return result
	}
	coreRunner.mu.Lock()
	same := coreRunner.cmd == cmd && coreRunner.startedAt.Equal(started) && coreRunner.groupController == controller
	coreRunner.mu.Unlock()
	if !same {
		return result
	}
	for _, v := range effectiveInbounds(settings) {
		if v.Enabled {
			result.Inbounds = append(result.Inbounds, connectionEntity{ID: v.ID, Name: v.Name, Type: v.Type})
		}
	}
	for _, p := range profiles {
		if p.Enabled {
			result.Outbounds = append(result.Outbounds, connectionEntity{ID: "profile-" + p.ID, Name: p.Name, Type: p.Type})
		}
	}
	for _, g := range settings.Groups {
		t := "fallback"
		if g.Type == "urltest" {
			t = "urltest"
		}
		result.Outbounds = append(result.Outbounds, connectionEntity{ID: "fallback-" + g.ID, Name: g.Name, Type: t})
	}
	result.Outbounds = append(result.Outbounds, connectionEntity{ID: "direct", Name: "Direct", Type: "direct"}, connectionEntity{ID: "block", Name: "Block", Type: "block"})
	sort.SliceStable(connections, func(i, j int) bool {
		a, b := connections[i], connections[j]
		if a.Start.Equal(b.Start) {
			return strings.Compare(a.ID, b.ID) < 0
		}
		return a.Start.After(b.Start)
	})
	result.Available = true
	result.Reason = ""
	result.Time = time.Now()
	result.CoreID = started.UTC().Format(time.RFC3339Nano)
	result.Upload = *raw.Upload
	result.Download = *raw.Download
	result.Count = len(connections)
	// Explicit cap prevents oversized responses from consuming a small router's memory.
	if len(connections) > 3000 {
		result.Truncated = true
		connections = connections[:3000]
	}
	labels := map[string]string{}
	if a.clients != nil && a.store != nil {
		saved := a.store.settingsSnapshot()
		for _, v := range saved.PanelDisplay.Clients {
			if v.Name != "" {
				labels[v.ID] = v.Name
			}
		}
	}
	inputMap := inputTypes(result)
	for i := range connections {
		connections[i].ClientLabel = labels[clientKey(connections[i], inputMap)]
		connections[i].CountryCode, connections[i].CountryName = "", ""
		if a.geo != nil {
			connections[i].CountryCode, connections[i].CountryName = a.geo.lookup(connections[i].Metadata.DestinationIP)
		}
	}
	result.Connections = connections
	if result.Connections == nil {
		result.Connections = []coreConnection{}
	}
	return result
}

// closeConnections affects the running core, not just the filtered UI snapshot.
func (a *App) closeConnections(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeBody(r, &body); err != nil || !body.Confirm {
		writeError(w, http.StatusBadRequest, "требуется подтверждение")
		return
	}
	// Prevent a simultaneous restart from changing the target controller while
	// this destructive request is in flight. The bounded timeout limits the lock.
	coreRunner.mu.Lock()
	defer coreRunner.mu.Unlock()
	controller := coreRunner.groupController
	if coreRunner.cmd == nil || controller.addr == "" {
		writeError(w, http.StatusConflict, "ядро остановлено или управление соединениями недоступно")
		return
	}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, "http://"+controller.addr+"/connections", nil)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "не удалось отправить команду ядру")
		return
	}
	req.Header.Set("Authorization", "Bearer "+controller.secret)
	resp, err := client.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "нет ответа от ядра; соединения могли быть закрыты — обновите список")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		writeError(w, http.StatusBadGateway, "ядро не подтвердило закрытие соединений")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var connectionIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (a *App) closeOneConnection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool   `json:"confirm"`
		ID      string `json:"id"`
		CoreID  string `json:"coreId"`
	}
	if err := decodeBody(r, &body); err != nil || !body.Confirm || !connectionIDPattern.MatchString(body.ID) || body.CoreID == "" {
		writeError(w, 400, "некорректное подтверждение или идентификатор соединения")
		return
	}
	coreRunner.mu.Lock()
	defer coreRunner.mu.Unlock()
	ctl := coreRunner.groupController
	if coreRunner.cmd == nil || ctl.addr == "" {
		writeError(w, 409, "ядро остановлено или управление соединениями недоступно")
		return
	}
	if coreRunner.startedAt.UTC().Format(time.RFC3339Nano) != body.CoreID {
		writeError(w, 409, "ядро было перезапущено; обновите список")
		return
	}
	client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, "http://"+ctl.addr+"/connections/"+body.ID, nil)
	if err != nil {
		writeError(w, 503, "не удалось отправить команду ядру")
		return
	}
	req.Header.Set("Authorization", "Bearer "+ctl.secret)
	resp, err := client.Do(req)
	if err != nil {
		writeError(w, 502, "нет ответа от ядра; соединение могло закрыться — обновите список")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		writeError(w, 502, "ядро не подтвердило команду")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
