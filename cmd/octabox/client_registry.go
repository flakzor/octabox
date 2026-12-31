package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const clientLimit = 1000

// Records are panel preferences, included in the existing settings backup.
type ClientRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	FirstSeen int64  `json:"firstSeen"`
	LastSeen  int64  `json:"lastSeen"`
}
type clientManager struct {
	mu       sync.RWMutex
	snapshot connectionSnapshot
	sampled  time.Time
	err      string
	limit    bool
}

func validateClientRecords(records []ClientRecord) error {
	if len(records) > clientLimit {
		return errors.New("слишком много клиентов")
	}
	seen := map[string]bool{}
	for _, r := range records {
		if len(r.ID) == 0 || len(r.ID) > 200 || !utf8.ValidString(r.ID) || strings.IndexFunc(r.ID, unicode.IsControl) >= 0 || seen[r.ID] {
			return errors.New("неверный или повторяющийся ID клиента")
		}
		seen[r.ID] = true
		switch {
		case strings.HasPrefix(r.ID, "tun:"):
			ip, err := netip.ParseAddr(strings.TrimPrefix(r.ID, "tun:"))
			if err != nil || ip.Unmap().String() != strings.TrimPrefix(r.ID, "tun:") {
				return errors.New("неверный IP клиента")
			}
		case strings.HasPrefix(r.ID, "socks:"):
			if len(strings.TrimPrefix(r.ID, "socks:")) == 0 {
				return errors.New("неверный ID входа")
			}
		default:
			return errors.New("неверный тип клиента")
		}
		if !utf8.ValidString(r.Name) || utf8.RuneCountInString(r.Name) > 80 || strings.IndexFunc(r.Name, unicode.IsControl) >= 0 {
			return errors.New("неверное имя клиента")
		}
		if r.FirstSeen < 0 || r.LastSeen < r.FirstSeen {
			return errors.New("неверное время активности")
		}
	}
	return nil
}
func clientKey(c coreConnection, inputs map[string]string) string {
	typ, tag, ok := strings.Cut(c.Metadata.Type, "/")
	if !ok || tag == "" {
		return ""
	}
	typ = strings.ToLower(typ)
	// Require the tag to belong to the core's active inbound, not a guess from its name.
	if inputs[tag] != typ {
		return ""
	}
	switch typ {
	case "socks":
		return "socks:" + tag
	case "tun":
		ip, err := netip.ParseAddr(c.Metadata.SourceIP)
		if err != nil {
			return ""
		}
		ip = ip.Unmap()
		if !ip.IsValid() || !ip.IsPrivate() {
			return ""
		}
		return "tun:" + ip.String()
	}
	return ""
}

// Client networks are a display/observation allowlist, not a routing policy.
// An empty list means all RFC1918 and IPv6 ULA addresses.
func normalizeClientNetworks(networks []string) ([]string, error) {
	if len(networks) > 64 {
		return nil, errors.New("не больше 64 подсетей")
	}
	private := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7")}
	out := make([]string, 0, len(networks))
	seen := map[string]bool{}
	for _, raw := range networks {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || p.Addr().Is4In6() {
			return nil, errors.New("укажите частную подсеть в формате CIDR, например 192.168.1.0/24")
		}
		p = p.Masked()
		ok := false
		for _, block := range private {
			if block.Contains(p.Addr()) && p.Bits() >= block.Bits() {
				ok = true
				break
			}
		}
		if !ok {
			return nil, errors.New("разрешены только частные подсети IPv4 и IPv6 ULA")
		}
		if !seen[p.String()] {
			out = append(out, p.String())
			seen[p.String()] = true
		}
	}
	return out, nil
}
func clientVisible(id string, settings Settings, hidden map[string]bool) bool {
	if hidden[id] {
		return false
	}
	if !strings.HasPrefix(id, "tun:") {
		return true
	}
	ip, err := netip.ParseAddr(strings.TrimPrefix(id, "tun:"))
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsPrivate() {
		return false
	}
	if len(settings.PanelDisplay.ClientNetworks) == 0 {
		return true
	}
	for _, raw := range settings.PanelDisplay.ClientNetworks {
		p, err := netip.ParsePrefix(raw)
		if err == nil && p.Contains(ip) {
			return true
		}
	}
	return false
}

// Hide only exact configured TUN interface addresses, never whole subnets.
func tunInterfaceClientIDs(s Settings) map[string]bool {
	ids := map[string]bool{}
	for _, in := range effectiveInbounds(s) {
		if !strings.EqualFold(in.Type, "tun") {
			continue
		}
		for _, part := range strings.FieldsFunc(in.Address, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
			prefix, err := netip.ParsePrefix(part)
			if err != nil {
				continue
			}
			ids["tun:"+prefix.Addr().Unmap().String()] = true
		}
	}
	return ids
}

func inputTypes(s connectionSnapshot) map[string]string {
	m := make(map[string]string, len(s.Inbounds))
	for _, in := range s.Inbounds {
		m[in.ID] = in.Type
	}
	return m
}

// Serialize changes with all existing settings writes; never modify the core.
func (a *App) mutateClientRecords(fn func(*[]ClientRecord) (bool, error)) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	next := cloneJSON(s.Settings)
	changed, err := fn(&next.PanelDisplay.Clients)
	if err != nil || !changed {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(s.dir, "settings.json"), append(data, '\n'), 0600); err != nil {
		return err
	}
	s.Settings = next
	return nil
}
func (a *App) observeClients(s connectionSnapshot) {
	cm := a.clients
	now := time.Now()
	limit := false
	var saveErr error
	if s.Available {
		types := inputTypes(s)
		current := a.store.settingsSnapshot()
		hidden := tunInterfaceClientIDs(current)
		seen := make(map[string]bool)
		for _, c := range s.Connections {
			if key := clientKey(c, types); key != "" && clientVisible(key, current, hidden) {
				seen[key] = true
			}
		}
		// Only write on new clients or once per minute, not for every poll.
		existing := map[string]ClientRecord{}
		for _, r := range current.PanelDisplay.Clients {
			existing[r.ID] = r
		}
		need := false
		for id := range seen {
			r, ok := existing[id]
			if !ok || now.Unix()-r.LastSeen >= 60 {
				need = true
				break
			}
		}
		if need {
			saveErr = a.mutateClientRecords(func(records *[]ClientRecord) (bool, error) {
				index := make(map[string]int, len(*records))
				for i, r := range *records {
					index[r.ID] = i
				}
				changed := false
				// Snapshot order is deterministic, so new cards do not randomly jump.
				for _, c := range s.Connections {
					id := clientKey(c, types)
					if id == "" || !seen[id] {
						continue
					}
					delete(seen, id)
					if i, ok := index[id]; ok {
						if now.Unix()-(*records)[i].LastSeen >= 60 {
							(*records)[i].LastSeen = now.Unix()
							changed = true
						}
						continue
					}
					if len(*records) >= clientLimit {
						limit = true
						continue
					}
					*records = append(*records, ClientRecord{ID: id, FirstSeen: now.Unix(), LastSeen: now.Unix()})
					index[id] = len(*records) - 1
					changed = true
				}
				return changed, nil
			})
		}
	}
	cm.mu.Lock()
	cm.snapshot = s
	cm.sampled = now
	cm.limit = limit
	if saveErr != nil {
		cm.err = "Не удалось сохранить список клиентов"
	} else {
		cm.err = ""
	}
	cm.mu.Unlock()
}
func (a *App) runClientObserver(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	a.observeClients(a.readConnectionSnapshot(ctx))
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			a.observeClients(a.readConnectionSnapshot(ctx))
		}
	}
}

type clientView struct {
	ClientRecord
	Kind        string           `json:"kind"`
	Address     string           `json:"address"`
	InboundName string           `json:"inboundName,omitempty"`
	Count       int              `json:"count"`
	Connections []coreConnection `json:"connections,omitempty"`
}

func (a *App) clientList(w http.ResponseWriter, r *http.Request) {
	if isUbuntu() || a.clients == nil {
		writeError(w, 404, "страница клиентов недоступна")
		return
	}
	a.clients.mu.RLock()
	snap := cloneJSON(a.clients.snapshot)
	sampled := a.clients.sampled
	errMsg := a.clients.err
	limit := a.clients.limit
	a.clients.mu.RUnlock()
	settings := a.store.settingsSnapshot()
	hidden := tunInterfaceClientIDs(settings)
	inbounds := map[string]ManagedInbound{}
	for _, v := range effectiveInbounds(settings) {
		inbounds[v.ID] = v
	}
	active := snap.Available && time.Since(sampled) < 20*time.Second
	types := inputTypes(snap)
	counts := map[string]int{}
	var details []coreConnection
	detailKey := r.URL.Query().Get("id")
	if active {
		for _, c := range snap.Connections {
			id := clientKey(c, types)
			if id == "" || !clientVisible(id, settings, hidden) {
				continue
			}
			counts[id]++
			if detailKey == id && len(details) < 200 {
				details = append(details, c)
			}
		}
	}
	views := make([]clientView, 0, len(settings.PanelDisplay.Clients))
	for _, record := range settings.PanelDisplay.Clients {
		if !clientVisible(record.ID, settings, hidden) {
			continue
		}
		v := clientView{ClientRecord: record, Count: counts[record.ID]}
		switch {
		case strings.HasPrefix(record.ID, "tun:"):
			v.Kind = "tun"
			v.Address = strings.TrimPrefix(record.ID, "tun:")
		case strings.HasPrefix(record.ID, "socks:"):
			v.Kind = "socks"
			tag := strings.TrimPrefix(record.ID, "socks:")
			if in, ok := inbounds[tag]; ok && in.Type == "socks" {
				v.Address = net.JoinHostPort(in.Listen, fmt.Sprint(in.Port))
				v.InboundName = in.Name
			} else {
				v.Address = "Вход удалён или недоступен"
			}
		default:
			continue
		}
		views = append(views, v)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]interface{}{"available": active, "reason": snap.Reason, "truncated": snap.Truncated, "sampledAt": sampled, "error": errMsg, "limitReached": limit, "clients": views, "clientNetworks": settings.PanelDisplay.ClientNetworks, "connections": details, "detailTruncated": detailKey != "" && counts[detailKey] > len(details)})
}
func (a *App) updateClient(w http.ResponseWriter, r *http.Request) {
	if isUbuntu() || a.clients == nil {
		writeError(w, 404, "страница клиентов недоступна")
		return
	}
	var req struct {
		ID    string    `json:"id"`
		Name  *string   `json:"name"`
		Order *[]string `json:"order"`
	}
	if decodeBody(r, &req) != nil || (req.Name == nil) == (req.Order == nil) {
		writeError(w, 400, "некорректный запрос")
		return
	}
	settings := a.store.settingsSnapshot()
	hidden := tunInterfaceClientIDs(settings)
	err := a.mutateClientRecords(func(records *[]ClientRecord) (bool, error) {
		if req.Name != nil {
			name := strings.TrimSpace(*req.Name)
			if utf8.RuneCountInString(name) > 80 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				return false, errors.New("имя должно быть не длиннее 80 символов и без управляющих знаков")
			}
			for i := range *records {
				if (*records)[i].ID == req.ID {
					(*records)[i].Name = name
					return true, nil
				}
			}
			return false, errors.New("клиент не найден; обновите список")
		}
		visible := map[string]ClientRecord{}
		for _, v := range *records {
			if clientVisible(v.ID, settings, hidden) {
				visible[v.ID] = v
			}
		}
		if len(*req.Order) != len(visible) || len(*req.Order) > clientLimit {
			return false, errors.New("список изменился; обновите страницу")
		}
		reordered := make([]ClientRecord, 0, len(visible))
		for _, id := range *req.Order {
			v, ok := visible[id]
			if !ok {
				return false, errors.New("неверный порядок")
			}
			reordered = append(reordered, v)
			delete(visible, id)
		}
		ordered := make([]ClientRecord, len(*records))
		j := 0
		for i, v := range *records {
			if !clientVisible(v.ID, settings, hidden) {
				ordered[i] = v
			} else {
				ordered[i] = reordered[j]
				j++
			}
		}
		*records = ordered
		return true, nil
	})
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// deleteClient removes only the panel's saved record; live traffic and the core
// are not modified. An observed client can be registered again on the next tick.
func (a *App) deleteClient(w http.ResponseWriter, r *http.Request) {
	if isUbuntu() || a.clients == nil {
		writeError(w, 404, "страница клиентов недоступна")
		return
	}
	var req struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if decodeBody(r, &req) != nil || !req.Confirm || req.ID == "" {
		writeError(w, 400, "требуется подтверждение и ID клиента")
		return
	}
	err := a.mutateClientRecords(func(records *[]ClientRecord) (bool, error) {
		for i, v := range *records {
			if v.ID == req.ID {
				*records = append((*records)[:i], (*records)[i+1:]...)
				return true, nil
			}
		}
		return false, errors.New("клиент не найден; обновите список")
	})
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
