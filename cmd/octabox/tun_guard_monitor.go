package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

// The monitor never stores credentials in status; the generation hash only
// lives in memory and is not exposed. All network mutations must occur while
// App.settingsMu is held, after validating both snapshot and interface index.
type tunMonitorEntry struct {
	state     tunGuardState
	process   int
	started   time.Time
	name      string
	kind      string
	status    string
	updated   time.Time
	unknowns  int
	lastUp    time.Time
	flapLevel int
}
type tunMonitor struct {
	app        *App
	mu         sync.Mutex
	entries    map[string]*tunMonitorEntry
	probe      tunGuardProbeFunc
	groupProbe func(context.Context, Settings, []Profile, string) tunGuardObservation
	change     func(string, int, bool) error
	discover   func(ManagedInbound) (string, error)
	tunOwner   func(int, string) error
	wake       chan struct{}
}
type tunMonitorCandidate struct {
	in         ManagedInbound
	settings   Settings
	profiles   []Profile
	pid        int
	started    time.Time
	index      int
	linkName   string
	up         bool
	generation string
}

func newTunMonitor(a *App) *tunMonitor {
	return &tunMonitor{app: a, entries: make(map[string]*tunMonitorEntry), probe: tunGuardRealProbe, groupProbe: tunGuardGroupCoreProbe, change: tunGuardLinkChange, discover: t2sDiscoverKeenetic, tunOwner: tunRecoveryOwner, wake: make(chan struct{}, 1)}
}

// Caller holds settingsMu. Never monitor a target whose saved configuration
// or enabled group members differ from the active core configuration.
func (m *tunMonitor) candidateLocked(id string) (tunMonitorCandidate, bool) {
	var c tunMonitorCandidate
	running, pid, started, _ := coreRunner.Running()
	if !running {
		return c, false
	}
	saved, profiles := m.app.store.Snapshot()
	active, activeProfiles := coreRunner.activeSnapshot()
	var in ManagedInbound
	found := false
	for _, v := range effectiveInbounds(saved) {
		if v.ID == id {
			in = v
			found = true
			break
		}
	}
	if !found || !in.Enabled || !in.MonitorOutbound || (in.Type != "tun" && in.Type != "socks") {
		return c, false
	}
	activeFound := false
	var activeIn ManagedInbound
	for _, v := range effectiveInbounds(active) {
		if v.ID == id && v.Enabled && v.Type == in.Type && v.Target == in.Target && (in.Type != "tun" || v.InterfaceName == in.InterfaceName) && (in.Type != "socks" || (v.Listen == in.Listen && v.Port == in.Port && v.Username == in.Username && v.Password == in.Password)) {
			activeFound = true
			activeIn = v
			break
		}
	}
	if !activeFound {
		return c, false
	}
	var p Profile
	var group *guardedGroup
	if strings.HasPrefix(in.Target, "group:") {
		savedGroup, e := guardedGroupFor(saved, profiles, in.Target)
		activeGroup, ae := guardedGroupFor(active, activeProfiles, in.Target)
		if e != nil || ae != nil || !reflect.DeepEqual(savedGroup, activeGroup) {
			return c, false
		}
		group = &savedGroup
	} else {
		var pok, aok bool
		var ap Profile
		p, pok = findProfile(profiles, in.Target)
		ap, aok = findProfile(activeProfiles, in.Target)
		if !pok || !aok || !p.Enabled || !reflect.DeepEqual(p, ap) {
			return c, false
		}
	}
	if in.Type == "tun" {
		if guardTunShape(in) != nil || guardTunShape(activeIn) != nil {
			return c, false
		}
		if isUbuntu() || in.InterfaceName == "" {
			return c, false
		}
		iface, err := net.InterfaceByName(in.InterfaceName)
		if err != nil {
			return c, false
		}
		addresses, err := iface.Addrs()
		if err != nil {
			return c, false
		}
		for _, address := range addresses {
			ip, _, e := net.ParseCIDR(address.String())
			if e != nil {
				return c, false
			}
			if ip.To4() == nil && !ip.IsLinkLocalUnicast() {
				return c, false
			}
		}
		c.index = iface.Index
		c.linkName = in.InterfaceName
		c.up = iface.Flags&net.FlagUp != 0
	} else if in.MonitorInterface != "" || in.MonitorAuto {
		name := in.MonitorInterface
		if in.MonitorAuto {
			var err error
			name, err = m.t2sAutoNameLocked(in)
			if err != nil {
				return c, false
			}
		}
		for _, other := range effectiveInbounds(saved) {
			if other.ID != in.ID && ((other.Type == "tun" && other.InterfaceName == name) || (other.MonitorInterface == name && other.MonitorOutbound && other.Enabled)) {
				return c, false
			}
		}
		if isUbuntu() || !t2sGuardName.MatchString(name) {
			return c, false
		}
		iface, err := net.InterfaceByName(name)
		if err != nil {
			return c, false
		}
		c.index, c.up, c.linkName = iface.Index, iface.Flags&net.FlagUp != 0, name
	} else {
		c.index = 1
		c.up = true
	}
	b, err := json.Marshal(struct {
		PID                                            int
		Started                                        time.Time
		In                                             ManagedInbound
		LinkName                                       string
		Profile                                        Profile
		TestURL, TestURL2, Store, Cert, CertPath, Core string
	}{pid, started, in, c.linkName, p, saved.TestURL, saved.TestURL2, saved.CertificateStore, saved.Certificate, saved.CertificatePath, saved.CorePath})
	if group != nil {
		b, err = json.Marshal(struct {
			Base  json.RawMessage
			Group guardedGroup
		}{b, *group})
	}
	if err != nil {
		return c, false
	}
	hash := sha256.Sum256(b)
	c.in = in
	c.settings = saved
	c.profiles = activeProfiles
	c.pid = pid
	c.started = started
	c.generation = fmt.Sprintf("%x", hash)
	return c, true
}

// restoreDisabledLocked attempts to undo only a transition this monitor made
// on the same interface in the same live core process. If verification fails,
// ownership is retained for a later retry instead of claiming success.
func (m *tunMonitor) restoreDisabledLocked(e *tunMonitorEntry) bool {
	if e.state.ownedIfindex == 0 || e.name == "" {
		return true
	}
	running, pid, started, _ := coreRunner.Running()
	if !running || pid != e.process || !started.Equal(e.started) {
		return true
	}
	iface, err := net.InterfaceByIndex(e.state.ownedIfindex)
	if err != nil || iface.Name != e.name {
		return true
	}
	if iface.Flags&net.FlagUp != 0 {
		return true
	}
	if e.kind == "tun" {
		owned, verifyErr := m.tunOwnedLockedForRestore(e.name, e.state.ownedIfindex, pid)
		if verifyErr != nil || !owned {
			log.Printf("TUN монитор: отказ восстановления %s: принадлежность не подтверждена: %v", e.name, verifyErr)
			return false
		}
	}
	if err = m.change(e.name, e.state.ownedIfindex, true); err != nil {
		log.Printf("TUN монитор: не удалось восстановить %s: %v", e.name, err)
		return false
	}
	log.Printf("TUN монитор: %s восстановлен после отключения контроля", e.name)
	return true
}

const tunMonitorInterval = 3 * time.Second
const tunRecoveryInterval = 3 * time.Second

// Adaptive probe spacing. A healthy outbound is checked at a moderate pace:
// every probe starts a temporary core and must not become steady load on the
// router. An open failure streak is confirmed fast (the cadence below) so a
// real outage downs the interface within seconds and the failover switch
// actually happens; the hardened probe (both sites must fail) is what keeps
// transient noise out. A downed interface is re-probed every recovery interval.
const tunHealthyInterval = 5 * time.Second

// Restore discipline: the first success opens a streak and the decisive
// success probe runs one restore window later, so a real outage produces one
// down and one up instead of a train of them.
const tunRestoreWindow = 6 * time.Second

// Anti-oscillation: every down/up cycle close on the heels of the previous one
// doubles the probe windows (up to the cap), so any failover loop driven by
// the panel's own actions decays instead of repeating forever. Twenty quiet
// minutes without actions reset the ladder.
const tunFlapWindow = 3 * time.Minute
const tunCalmWindow = 20 * time.Minute
const tunEscalationMax = 2 * time.Minute

func escalatedWindow(base time.Duration, level int) time.Duration {
	w := base
	for i := 0; i < level; i++ {
		if w >= tunEscalationMax {
			return tunEscalationMax
		}
		w *= 2
	}
	if w > tunEscalationMax {
		return tunEscalationMax
	}
	return w
}

func (m *tunMonitor) probeDue(id string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[id]
	if e == nil {
		return true
	}
	if e.state.ownedIfindex != 0 {
		if !e.state.successSince.IsZero() {
			return !now.Before(e.state.successSince.Add(escalatedWindow(tunRestoreWindow, e.flapLevel)))
		}
		return e.updated.IsZero() || !now.Before(e.updated.Add(tunRecoveryInterval))
	}
	if !e.state.failSince.IsZero() {
		return e.updated.IsZero() || !now.Before(e.updated.Add(escalatedWindow(tunRecoveryInterval, e.flapLevel)))
	}
	return e.updated.IsZero() || !now.Before(e.updated.Add(tunHealthyInterval))
}

func (m *tunMonitor) run(ctx context.Context) {
	for {
		m.cycle(ctx)
		// Wait after the whole cycle, rather than accumulating ticker events
		// during a slow probe. This prevents overlapping or burst probes.
		timer := time.NewTimer(tunMonitorInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-m.wake:
			timer.Stop()
			// Settings were applied: healthy inputs are probed at once. An
			// open failure streak keeps its anchor so a forced probe can never
			// deliver two close failures; the state machine re-probes anyway
			// because a changed generation resets its counters.
			m.mu.Lock()
			for _, e := range m.entries {
				e.updated = time.Time{}
			}
			m.mu.Unlock()
		}
	}
}

// The core process can return from Start before its TUN appears, especially on
// slower routers. Retry reconciliation briefly without running extra outbound
// probes. The normal monitor remains the only scheduled probe loop.
func (m *tunMonitor) fastStartupReconcile() {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		m.app.settingsMu.Lock()
		saved := m.app.store.settingsSnapshot()
		m.mu.Lock()
		m.reconcileTunJournalLocked(saved)
		j, err := tunRecoveryRead(m.app.store.dir)
		running, pid, _, _ := coreRunner.Running()
		pending := false
		if err == nil {
			for _, r := range j.Records {
				if !running || r.Core.PID != pid || r.Pending {
					pending = true
					break
				}
			}
		}
		m.mu.Unlock()
		m.app.settingsMu.Unlock()
		if err != nil || !pending {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}
func (m *tunMonitor) cycle(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	m.app.settingsMu.Lock()
	saved := m.app.store.settingsSnapshot()
	ids := make([]string, 0)
	present := make(map[string]bool)
	for _, in := range effectiveInbounds(saved) {
		if in.MonitorOutbound && in.Enabled {
			ids = append(ids, in.ID)
			present[in.ID] = true
		}
	}
	m.mu.Lock()
	m.reconcileT2SJournalLocked(saved)
	m.reconcileTunJournalLocked(saved)
	for id, e := range m.entries {
		if !present[id] && m.restoreDisabledLocked(e) {
			delete(m.entries, id)
		}
	}
	m.mu.Unlock()
	m.app.settingsMu.Unlock()
	sort.Strings(ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if m.probeDue(id, time.Now()) {
			m.check(ctx, id)
		}
	}
}
func (m *tunMonitor) check(ctx context.Context, id string) {
	m.app.settingsMu.Lock()
	c, ok := m.candidateLocked(id)
	m.app.settingsMu.Unlock()
	if !ok {
		m.setUnavailable(id)
		return
	}
	var observation tunGuardObservation
	if strings.HasPrefix(c.in.Target, "group:") && m.groupProbe != nil {
		observation = m.groupProbe(ctx, c.settings, c.profiles, c.in.Target)
	} else {
		observation = tunGuardProbe(ctx, c.settings, c.profiles, c.in.Target, m.probe)
	}
	if ctx.Err() != nil {
		return
	}
	m.app.settingsMu.Lock()
	defer m.app.settingsMu.Unlock()
	current, ok := m.candidateLocked(id)
	if !ok || c.generation != current.generation || c.index != current.index {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[id]
	if e == nil {
		e = &tunMonitorEntry{}
		m.entries[id] = e
	}
	if e.process != 0 && (e.process != current.pid || !e.started.Equal(current.started)) {
		e.state = tunGuardState{}
	}
	e.process = current.pid
	e.started = current.started
	e.name = current.linkName
	e.kind = current.in.Type
	now := time.Now()
	e.updated = now
	streakStart := e.state.failSince
	if e.flapLevel > 0 && e.state.ownedIfindex == 0 && !e.lastUp.IsZero() && now.Sub(e.lastUp) >= tunCalmWindow {
		e.flapLevel = 0
	}
	if observation == tunGuardUnknown {
		e.unknowns++
	} else {
		e.unknowns = 0
	}
	suffix := ""
	if current.in.MonitorAuto {
		suffix = " (" + current.linkName + ")"
	}
	verdict := "проверка не удалась"
	switch observation {
	case tunGuardSuccess:
		verdict = "доступен"
	case tunGuardFailure:
		verdict = "недоступен"
	}
	if current.in.Type == "socks" && current.linkName == "" {
		e.status = verdict + suffix
		return
	}
	if current.in.Type == "tun" {
		owned, err := m.tunOwnedLocked(id, current.linkName, current.index, current.pid)
		if err != nil {
			e.status = "ошибка журнала TUN"
			log.Printf("TUN recovery: %v", err)
			return
		}
		if owned && !current.up {
			e.state.ownedIfindex = current.index
		}
		if owned && current.up {
			if err = m.tunRemoveLocked(id); err != nil {
				e.status = "ошибка журнала TUN"
				return
			}
			e.state.ownedIfindex = 0
		}
	}
	if current.in.Type == "socks" {
		owned, err := m.t2sOwnedLocked(id, current.linkName, current.index)
		if err != nil {
			e.status = "ошибка журнала интерфейса"
			log.Printf("t2s journal: %v", err)
			return
		}
		if owned && !current.up {
			e.state.ownedIfindex = current.index
		}
		if owned && current.up {
			if err := m.t2sRemoveLocked(id); err != nil {
				e.status = "ошибка журнала интерфейса"
				return
			}
			e.state.ownedIfindex = 0
		}
	}
	action := e.state.decision(current.generation, true, true, current.up, current.index, observation, now, 2, 2)
	if action == tunGuardNoAction {
		// Transient probe noise must not flip the displayed state. The verdict
		// changes only on proof: a success, a failure the guard cannot act on
		// (the link is already down), persistent check errors, or the action
		// branches below.
		switch {
		case e.state.ownedIfindex != 0:
			e.status = "отключён: outbound недоступен" + suffix
		case observation == tunGuardSuccess:
			e.status = "доступен" + suffix
			if !streakStart.IsZero() {
				log.Printf("монитор интерфейса: %s: кратковременный отказ outbound не подтверждён (%v)", e.name, now.Sub(streakStart).Round(time.Second))
			}
		case observation == tunGuardFailure && !current.up:
			e.status = "недоступен" + suffix
		case e.unknowns >= 2:
			e.status = "проверка не удалась" + suffix
		case strings.HasPrefix(e.status, "восстановлен"):
			e.status = "доступен" + suffix
		case e.status == "":
			e.status = verdict + suffix
		}
		return
	}
	up := action == tunGuardRequestUp
	name := e.name
	if current.in.Type == "tun" && !up {
		if err := m.tunRecordLocked(id, name, current.index, current.pid, current.in, current.settings, current.profiles); err != nil {
			e.status = "ошибка записи журнала TUN"
			log.Printf("TUN recovery: %v", err)
			return
		}
	}
	if current.in.Type == "socks" && !up {
		if err := m.t2sRecordLocked(id, name, current.index, current.in); err != nil {
			e.status = "ошибка записи журнала"
			log.Printf("t2s journal: %v", err)
			return
		}
	}
	if err := m.change(name, current.index, up); err != nil {
		e.status = "ошибка управления TUN"
		log.Printf("монитор интерфейса: %s: %v", name, err)
		return
	}
	e.state.completed(action, current.index, true)
	if up {
		e.lastUp = now
	} else if !e.lastUp.IsZero() && now.Sub(e.lastUp) < tunFlapWindow {
		e.flapLevel++
		log.Printf("монитор интерфейса: %s: повторное отключение вскоре после восстановления — окна проверок увеличены (уровень %d)", name, e.flapLevel)
	}
	if current.in.Type == "tun" && up {
		if err := m.tunRemoveLocked(id); err != nil {
			e.status = "восстановлен, ошибка журнала TUN"
			log.Printf("TUN recovery: %v", err)
			return
		}
	}
	if current.in.Type == "socks" && up {
		if err := m.t2sRemoveLocked(id); err != nil {
			e.status = "восстановлен, ошибка журнала"
			log.Printf("t2s journal: %v", err)
			return
		}
	}
	if up {
		e.status = "восстановлен"
		log.Printf("монитор интерфейса: %s восстановлен", name)
	} else {
		if !streakStart.IsZero() {
			log.Printf("монитор интерфейса: %s: подтверждённый отказ outbound (неудачные проверки в течение %v)", name, now.Sub(streakStart).Round(time.Second))
		}
		e.status = "отключён: outbound недоступен"
		log.Printf("монитор интерфейса: %s отключён: outbound недоступен", name)
	}
	if current.in.MonitorAuto {
		e.status += " (" + name + ")"
	}
}
func (m *tunMonitor) setUnavailable(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[id]
	if e == nil {
		e = &tunMonitorEntry{}
		m.entries[id] = e
	}
	e.status = "ожидает ядро, интерфейс или однозначное совпадение"
	e.updated = time.Now()
}
func (m *tunMonitor) statuses() map[string]string {
	out := make(map[string]string)
	if m == nil {
		return out
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.entries {
		out[id] = e.status
	}
	return out
}

// Direct and block are not remotely testable proxy targets. Groups are
// monitored by their enabled individual profiles rather than an ephemeral
// group selection, which may differ from the live core selection.
func validateOutboundMonitoring(s Settings, profiles []Profile) error {
	names := make(map[string]bool)
	for _, in := range effectiveInbounds(s) {
		if in.MonitorAuto && (in.Type != "socks" || in.MonitorInterface != "" || isUbuntu()) {
			return fmt.Errorf("контроль %s: автопоиск допустим только для SOCKS5 на Keenetic без ручного имени", in.ID)
		}
		if in.MonitorInterface != "" {
			if in.Type != "socks" || (!t2sGuardName.MatchString(in.MonitorInterface) || len(in.MonitorInterface) > 15) || isUbuntu() {
				return fmt.Errorf("контроль %s: допустимо только имя t2sN на Keenetic", in.ID)
			}
			if names[in.MonitorInterface] {
				return fmt.Errorf("интерфейс %s указан несколько раз", in.MonitorInterface)
			}
			names[in.MonitorInterface] = true
		}
		if !in.MonitorOutbound || !in.Enabled {
			continue
		}
		if in.Type != "tun" && in.Type != "socks" {
			return fmt.Errorf("монитор доступен только для TUN и SOCKS5")
		}
		if in.Type == "tun" {
			if err := guardTunShape(in); err != nil {
				return err
			}
		}
		if in.Target == "" || in.Target == "direct" || in.Target == "block" {
			return fmt.Errorf("контроль %s: выберите профиль или группу", in.ID)
		}
		if strings.HasPrefix(in.Target, "group:") {
			if _, err := guardedGroupFor(s, profiles, in.Target); err != nil {
				return fmt.Errorf("контроль %s: группа или её участники недоступны", in.ID)
			}
		} else {
			p, ok := findProfile(profiles, in.Target)
			if !ok || !p.Enabled {
				return fmt.Errorf("контроль %s: исходящий профиль не найден или выключен", in.ID)
			}
		}
	}
	for _, in := range effectiveInbounds(s) {
		if in.Type == "tun" && in.InterfaceName != "" && names[in.InterfaceName] {
			return fmt.Errorf("интерфейс %s уже используется TUN входом", in.InterfaceName)
		}
	}
	return nil
}

// Kernel may delete global IPv6 addresses on IFF_DOWN and may remove routes;
// sing-box does not reinstall them on IFF_UP. Limit the first implementation
// to IPv4 TUNs without sing-box route automation. mt-c owns its own routes.
func guardTunShape(in ManagedInbound) error {
	if in.AutoRoute || in.AutoRedirect || in.StrictRoute {
		return fmt.Errorf("контроль %s: TUN с системными маршрутами пока не поддерживается", in.ID)
	}
	addresses := splitCommaList(in.Address)
	if len(addresses) == 0 {
		return fmt.Errorf("контроль %s: укажите IPv4-адрес TUN", in.ID)
	}
	for _, address := range addresses {
		ip, _, err := net.ParseCIDR(address)
		if err != nil || ip.To4() == nil {
			return fmt.Errorf("контроль %s: пока поддерживается только IPv4 TUN", in.ID)
		}
	}
	return nil
}
