package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Subscription struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}
type subscriptionItem struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Type   string `json:"type,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type subscriptionPreview struct {
	Expires  time.Time
	Baseline string
	Settings Settings
	Profiles []Profile
	Items    []subscriptionItem
}

const maxSubscriptionBytes = 2 << 20

// Public-only DNS resolution performed on each connection prevents DNS rebinding and redirects to private services.
func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() && (!netip.MustParsePrefix("2000::/3").Contains(ip) || netip.MustParsePrefix("2002::/16").Contains(ip)) {
		return false
	}
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "2001::/23", "64:ff9b:1::/48"} {
		if netip.MustParsePrefix(p).Contains(ip) {
			return false
		}
	}
	return true
}
func validateSubscriptionURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(raw) > 8192 {
		return nil, fmt.Errorf("укажите HTTPS-ссылку без логина и фрагмента")
	}
	return u, nil
}
func fetchSubscription(ctx context.Context, raw string) ([]byte, error) {
	if _, err := validateSubscriptionURL(raw); err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 8 * time.Second}
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		resolved, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(resolved) == 0 {
			return nil, fmt.Errorf("не удалось определить адрес сервера")
		}
		for _, ip := range resolved {
			if !publicAddress(ip) {
				return nil, fmt.Errorf("локальные и служебные адреса запрещены")
			}
		}
		for _, ip := range resolved {
			conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
		}
		return nil, fmt.Errorf("не удалось подключиться")
	}}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return fmt.Errorf("слишком много перенаправлений")
		}
		_, err := validateSubscriptionURL(req.URL.String())
		return err
	}}
	return fetchSubscriptionResponse(ctx, raw, &client)
}

// Kept separate so the real HTTPS response path can be exercised with a test CA.
func fetchSubscriptionResponse(ctx context.Context, raw string, client *http.Client) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, fmt.Errorf("неверная ссылка подписки")
	}
	req.Header.Set("User-Agent", "octabox/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("не удалось загрузить подписку; проверьте адрес, сеть и сертификат")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("сервер подписки ответил HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBytes+1))
	if err != nil || len(data) > maxSubscriptionBytes {
		return nil, fmt.Errorf("ответ слишком большой или не удалось его прочитать")
	}
	return data, nil
}
func decodeSubscription(data []byte) ([]string, error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if text == "" {
		return nil, fmt.Errorf("сервер вернул пустую подписку")
	}
	if !strings.Contains(text, "://") {
		compact := strings.Join(strings.Fields(text), "")
		var decoded []byte
		var err error
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			decoded, err = enc.DecodeString(compact)
			if err == nil {
				break
			}
		}
		if err != nil {
			return nil, fmt.Errorf("неподдерживаемый формат подписки: ожидается список ссылок или Base64")
		}
		text = string(decoded)
	}
	lines := splitLinks(text)
	if len(lines) == 0 || len(lines) > 1000 {
		return nil, fmt.Errorf("подписка пуста или содержит больше 1000 записей")
	}
	return lines, nil
}
func protocolHash(p Profile) string {
	x := struct {
		Type        string
		VLESS       *VLESSOptions
		Trojan      *TrojanOptions
		AnyTLS      *AnyTLSOptions
		TUIC        *TUICOptions
		Hysteria2   *Hysteria2Options
		Mieru       *MieruOptions
		Naive       *NaiveOptions
		TrustTunnel *TrustTunnelOptions
	}{p.Type, p.VLESS, p.Trojan, p.AnyTLS, p.TUIC, p.Hysteria2, p.Mieru, p.Naive, p.TrustTunnel}
	b, _ := json.Marshal(x)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Show field names rather than potentially sensitive server values in the preview.
func subscriptionChangedFields(a, b Profile) string {
	fieldMap := func(p Profile) map[string]json.RawMessage {
		raw, _ := json.Marshal(p)
		var root map[string]json.RawMessage
		_ = json.Unmarshal(raw, &root)
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(root[p.Type], &fields)
		return fields
	}
	left, right := fieldMap(a), fieldMap(b)
	keys := map[string]bool{}
	for k := range left {
		keys[k] = true
	}
	for k := range right {
		keys[k] = true
	}
	var changed []string
	for k := range keys {
		if string(left[k]) != string(right[k]) {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	return strings.Join(changed, ", ")
}
func subscriptionWarnings(p Profile) string {
	warnings := profileWarnings(p)
	if p.VLESS != nil && strings.Contains(p.VLESS.Extra["encryption"], ".0rtt.") {
		warnings = append(warnings, "VLESS Encryption 0-RTT может допускать повтор данных")
	}
	insecure := false
	switch p.Type {
	case "vless":
		insecure = p.VLESS != nil && p.VLESS.Insecure && (p.VLESS.Security == "tls" || p.VLESS.Security == "reality")
	case "trojan":
		insecure = p.Trojan != nil && p.Trojan.Insecure && (p.Trojan.Security == "tls" || p.Trojan.Security == "reality")
	case "anytls":
		insecure = p.AnyTLS != nil && p.AnyTLS.Insecure
	case "tuic":
		insecure = p.TUIC != nil && p.TUIC.Insecure
	case "hysteria2":
		insecure = p.Hysteria2 != nil && p.Hysteria2.Insecure
	case "trusttunnel":
		insecure = p.TrustTunnel != nil && p.TrustTunnel.Insecure
	}
	if insecure {
		warnings = append(warnings, "Проверка сертификата отключена — соединение может быть перехвачено")
	}
	return strings.Join(warnings, "; ")
}
func joinSubscriptionDetails(values ...string) string {
	var out []string
	for _, s := range values {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}
func subscriptionBaseline(s Settings, p []Profile) string {
	b, _ := json.Marshal(struct {
		S Settings
		P []Profile
	}{s, p})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func makeSubscriptionPlan(s Settings, old []Profile, sub Subscription, lines []string) (Settings, []Profile, []subscriptionItem, error) {
	if len(sub.Name) > 100 {
		return s, nil, nil, fmt.Errorf("название не более 100 символов")
	}
	sub.Name = strings.TrimSpace(sub.Name)
	if sub.Name == "" {
		sub.Name = "Подписка"
	}
	existing := map[string][]int{}
	for i, p := range old {
		if p.SubscriptionID == sub.ID {
			key := p.Type + "\x00" + p.SubscriptionName
			existing[key] = append(existing[key], i)
		}
	}
	type entry struct {
		p   Profile
		key string
	}
	entries := []entry{}
	items := []subscriptionItem{}
	counts := map[string]int{}
	for _, line := range lines {
		p, err := parseAnyLink(line)
		if err != nil {
			items = append(items, subscriptionItem{Action: "unsupported", Name: "Запись подписки", Detail: "Неизвестный или неподдерживаемый формат"})
			continue
		}
		if err = validateProfileInput(*p); err != nil {
			items = append(items, subscriptionItem{Action: "invalid", Name: p.Name, Type: p.Type, Detail: "Неверные параметры"})
			continue
		}
		if _, err = buildOutbound(*p); err != nil {
			items = append(items, subscriptionItem{Action: "invalid", Name: p.Name, Type: p.Type, Detail: "Параметры не поддерживаются"})
			continue
		}
		key := p.Type + "\x00" + p.Name
		entries = append(entries, entry{*p, key})
		counts[key]++
	}
	if len(entries) == 0 {
		return s, nil, items, fmt.Errorf("не найдено поддерживаемых профилей; текущие данные не изменены")
	}
	next := cloneJSON(old)
	seen := map[int]bool{}
	now := time.Now()
	for _, e := range entries {
		matches := existing[e.key]
		if counts[e.key] != 1 || len(matches) > 1 {
			items = append(items, subscriptionItem{Action: "ambiguous", Name: e.p.Name, Type: e.p.Type, Detail: "Повторяющееся имя и тип; оставлено без изменений"})
			for _, i := range matches {
				seen[i] = true
			}
			continue
		}
		p := e.p
		p.SubscriptionID = sub.ID
		p.SubscriptionName = p.Name
		p.SubscriptionSourceHash = protocolHash(p)
		if len(matches) == 0 {
			p.ID = newID()
			p.CreatedAt = now
			p.UpdatedAt = now
			p.Enabled = true
			next = append(next, p)
			items = append(items, subscriptionItem{Action: "add", Name: p.Name, Type: p.Type, Detail: subscriptionWarnings(p)})
			continue
		}
		i := matches[0]
		seen[i] = true
		prev := next[i]
		if prev.SubscriptionSourceHash == "" || protocolHash(prev) != prev.SubscriptionSourceHash {
			// It is present again, although its local edits remain untouched.
			next[i].SubscriptionMissing = false
			items = append(items, subscriptionItem{Action: "conflict", Name: prev.Name, Type: prev.Type, Detail: "Профиль изменён вручную; оставлен без изменений"})
			continue
		}
		p.ID = prev.ID
		p.Name = prev.Name
		p.CreatedAt = prev.CreatedAt
		p.Enabled = prev.Enabled
		p.UpdatedAt = prev.UpdatedAt
		p.SubscriptionMissing = false
		if p.SubscriptionSourceHash != prev.SubscriptionSourceHash {
			p.UpdatedAt = now
			items = append(items, subscriptionItem{Action: "change", Name: prev.Name, Type: p.Type, Detail: joinSubscriptionDetails("Совпадение по имени и типу; проверьте перед применением", "Изменённые поля: "+subscriptionChangedFields(prev, p), subscriptionWarnings(p))})
		} else {
			items = append(items, subscriptionItem{Action: "same", Name: prev.Name, Type: p.Type, Detail: subscriptionWarnings(p)})
		}
		next[i] = p
	}
	for _, idxs := range existing {
		for _, i := range idxs {
			if !seen[i] {
				next[i].SubscriptionMissing = true
				items = append(items, subscriptionItem{Action: "missing", Name: old[i].Name, Type: old[i].Type, Detail: "Профиль сохранён без удаления"})
			}
		}
	}
	if len(next) > 1000 {
		return s, nil, nil, fmt.Errorf("не более 1000 профилей")
	}
	sub.UpdatedAt = now
	found := false
	for i := range s.Subscriptions {
		if s.Subscriptions[i].ID == sub.ID {
			s.Subscriptions[i] = sub
			found = true
			break
		}
	}
	if !found {
		if len(s.Subscriptions) >= 50 {
			return s, nil, nil, fmt.Errorf("не более 50 подписок")
		}
		s.Subscriptions = append(s.Subscriptions, sub)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Action < items[j].Action })
	return s, next, items, nil
}
func (a *App) previewSubscription(w http.ResponseWriter, r *http.Request) {
	// A new attempt, even a failed one, invalidates older cleanup confirmations.
	a.subscriptionMu.Lock()
	a.subscriptionCleanupGeneration++
	a.subscriptionCleanupPreviews = nil
	a.subscriptionMu.Unlock()
	var b struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	s, profiles := a.store.Snapshot()
	sub := Subscription{}
	if b.ID != "" {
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
	} else {
		sub = Subscription{ID: newID(), Name: b.Name, URL: strings.TrimSpace(b.URL)}
	}
	fetch := a.subscriptionFetch
	if fetch == nil {
		fetch = fetchSubscription
	}
	data, err := fetch(r.Context(), sub.URL)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	lines, err := decodeSubscription(data)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	next, np, items, err := makeSubscriptionPlan(cloneJSON(s), profiles, sub, lines)
	if err != nil {
		if len(items) > 0 {
			writeJSON(w, 200, map[string]interface{}{"token": "", "items": items, "name": sub.Name, "error": err.Error()})
		} else {
			writeError(w, 400, err.Error())
		}
		return
	}
	token := newID() + newID()
	a.subscriptionMu.Lock()
	if a.subscriptionPreviews == nil {
		a.subscriptionPreviews = map[string]subscriptionPreview{}
	}
	for k, v := range a.subscriptionPreviews {
		if time.Now().After(v.Expires) {
			delete(a.subscriptionPreviews, k)
		}
	}
	if len(a.subscriptionPreviews) >= 3 {
		// Bound memory on small routers; evicted previews must be requested again.
		oldest := ""
		var expiry time.Time
		for key, value := range a.subscriptionPreviews {
			if oldest == "" || value.Expires.Before(expiry) {
				oldest = key
				expiry = value.Expires
			}
		}
		delete(a.subscriptionPreviews, oldest)
	}
	a.subscriptionPreviews[token] = subscriptionPreview{Expires: time.Now().Add(5 * time.Minute), Baseline: subscriptionBaseline(s, profiles), Settings: next, Profiles: np, Items: items}
	a.subscriptionMu.Unlock()
	writeJSON(w, 200, map[string]interface{}{"token": token, "items": items, "name": sub.Name})
}
func (a *App) applySubscription(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	a.subscriptionMu.Lock()
	plan, ok := a.subscriptionPreviews[b.Token]
	delete(a.subscriptionPreviews, b.Token)
	a.subscriptionMu.Unlock()
	if !ok || time.Now().After(plan.Expires) {
		writeError(w, 409, "предварительная проверка устарела; выполните её снова")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s, old := a.store.Snapshot()
	if subscriptionBaseline(s, old) != plan.Baseline {
		writeError(w, 409, "настройки изменились; повторите проверку подписки")
		return
	}
	if err := validateGroups(plan.Settings, plan.Profiles); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	running, _, _, _ := coreRunner.Running()
	activeS, activeP := coreRunner.activeSnapshot()
	restarted := false
	if running && !sameEffectiveCore(activeS, activeP, plan.Settings, plan.Profiles) {
		if err := coreRunner.Restart(plan.Settings, plan.Profiles); err != nil {
			writeError(w, 400, "не удалось применить конфигурацию: "+err.Error())
			return
		}
		restarted = true
	} else if !running {
		if err := checkCandidate(plan.Settings, plan.Profiles); err != nil {
			writeError(w, 400, "проверка конфигурации: "+err.Error())
			return
		}
	}
	if err := a.store.replaceBackup(plan.Settings, plan.Profiles); err != nil {
		if restarted {
			if e := coreRunner.Restart(activeS, activeP); e != nil {
				writeError(w, 500, "ошибка сохранения и восстановления ядра: "+e.Error())
				return
			}
		}
		writeError(w, 500, "ошибка сохранения")
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "restarted": restarted})
}
func (a *App) deleteSubscription(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID string `json:"id"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s, p := a.store.Snapshot()
	found := false
	for i, v := range s.Subscriptions {
		if v.ID == b.ID {
			s.Subscriptions = append(s.Subscriptions[:i], s.Subscriptions[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		writeError(w, 404, "подписка не найдена")
		return
	}
	for i := range p {
		if p[i].SubscriptionID == b.ID {
			p[i].SubscriptionID = ""
			p[i].SubscriptionName = ""
			p[i].SubscriptionSourceHash = ""
			p[i].SubscriptionMissing = false
		}
	}
	if err := a.store.replaceBackup(s, p); err != nil {
		writeError(w, 500, "ошибка сохранения")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (a *App) editSubscription(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if decodeBody(r, &b) != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	b.URL = strings.TrimSpace(b.URL)
	if b.Name == "" || len(b.Name) > 100 {
		writeError(w, 400, "название обязательно, не более 100 символов")
		return
	}
	if _, err := validateSubscriptionURL(b.URL); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s, p := a.store.Snapshot()
	found := false
	for i := range s.Subscriptions {
		if s.Subscriptions[i].ID == b.ID {
			s.Subscriptions[i].Name = b.Name
			s.Subscriptions[i].URL = b.URL
			found = true
			break
		}
	}
	if !found {
		writeError(w, 404, "подписка не найдена")
		return
	}
	if err := a.store.replaceBackup(s, p); err != nil {
		writeError(w, 500, "ошибка сохранения")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
