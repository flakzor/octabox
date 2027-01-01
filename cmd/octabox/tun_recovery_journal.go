package main

// Persisted ownership records for panel-created TUN devices. The journal is
// rejected if core identity or TUN ownership cannot be proven.
import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type tunRecoveryRecord struct {
	InboundID string       `json:"inbound_id"`
	Name      string       `json:"name"`
	Index     int          `json:"index"`
	Core      coreIdentity `json:"core"`
	Signature string       `json:"signature,omitempty"`
	Pending   bool         `json:"pending_down,omitempty"`
}
type tunRecoveryJournal struct {
	Version int                 `json:"version"`
	Records []tunRecoveryRecord `json:"records"`
}

func (j tunRecoveryJournal) validate() error {
	if j.Version != 1 {
		return fmt.Errorf("unsupported journal version")
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	indices := map[int]bool{}
	for _, r := range j.Records {
		if r.InboundID == "" || r.Name == "" || len(r.Name) > 15 || strings.ContainsAny(r.Name, "/\x00\n\r") || r.Index < 1 || r.Core.PID < 2 || r.Core.Start == "" || r.Core.Boot == "" || r.Core.Inode == 0 {
			return fmt.Errorf("invalid record")
		}
		if ids[r.InboundID] || names[r.Name] || indices[r.Index] {
			return fmt.Errorf("duplicate record")
		}
		ids[r.InboundID] = true
		names[r.Name] = true
		indices[r.Index] = true
	}
	return nil
}
func tunRecoveryRead(dir string) (tunRecoveryJournal, error) {
	j := tunRecoveryJournal{}
	b, e := os.ReadFile(filepath.Join(dir, "tun-recovery-journal.json"))
	if os.IsNotExist(e) {
		return tunRecoveryJournal{Version: 1}, nil
	}
	if e != nil {
		return j, e
	}
	if len(b) > 65536 {
		return j, fmt.Errorf("journal too large")
	}
	if e = json.Unmarshal(b, &j); e != nil {
		return j, e
	}
	if e = j.validate(); e != nil {
		return j, e
	}
	return j, nil
}
func tunRecoveryWrite(dir string, j tunRecoveryJournal) error {
	if e := j.validate(); e != nil {
		return e
	}
	b, e := json.Marshal(j)
	if e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(dir, "tun-recovery-journal.json"), append(b, '\n'), 0600); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}

// Verify the live process still has the TUN device open, not just a reused PID
// and ifindex. If the kernel cannot show fdinfo, fail closed.
func tunRecoveryOwner(pid int, name string) error {
	entries, e := os.ReadDir(fmt.Sprintf("/proc/%d/fdinfo", pid))
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if _, e = strconv.Atoi(entry.Name()); e != nil {
			continue
		}
		b, e := os.ReadFile(filepath.Join(fmt.Sprintf("/proc/%d/fdinfo", pid), entry.Name()))
		if e != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == "iff:" && f[1] == name {
				return nil
			}
		}
	}
	return fmt.Errorf("TUN is not owned by the recorded process")
}
func tunRecoveryCheckIdentity(r tunRecoveryRecord) error {
	actual, e := identifyCore(r.Core.PID)
	if e != nil {
		return e
	}
	if actual != r.Core {
		return fmt.Errorf("core identity changed")
	}
	iface, e := net.InterfaceByIndex(r.Index)
	if e != nil {
		return e
	}
	if iface.Name != r.Name {
		return fmt.Errorf("interface identity changed")
	}
	return tunRecoveryOwner(r.Core.PID, r.Name)
}

// All functions below are serialized by App.settingsMu and tunMonitor.mu.
func (m *tunMonitor) tunRecordLocked(id, name string, index, pid int, in ManagedInbound, settings Settings, profiles []Profile) error {
	signature, e := tunRecoverySignature(in, settings, profiles)
	if e != nil {
		return e
	}
	ident, e := identifyCore(pid)
	if e != nil {
		return e
	}
	if e = m.tunOwner(pid, name); e != nil {
		return e
	}
	j, e := tunRecoveryRead(m.app.store.dir)
	if e != nil {
		return e
	}
	j.Records = append(j.Records, tunRecoveryRecord{InboundID: id, Name: name, Index: index, Core: ident, Signature: signature})
	return tunRecoveryWrite(m.app.store.dir, j)
}
func (m *tunMonitor) tunRemoveLocked(id string) error {
	j, e := tunRecoveryRead(m.app.store.dir)
	if e != nil {
		return e
	}
	kept := j.Records[:0]
	for _, r := range j.Records {
		if r.InboundID != id {
			kept = append(kept, r)
		}
	}
	j.Records = kept
	return tunRecoveryWrite(m.app.store.dir, j)
}
func (m *tunMonitor) tunOwnedLocked(id, name string, index, pid int) (bool, error) {
	j, e := tunRecoveryRead(m.app.store.dir)
	if e != nil {
		return false, e
	}
	for _, r := range j.Records {
		if r.InboundID == id {
			if r.Pending {
				return false, fmt.Errorf("TUN transfer pending")
			}
			if r.Name != name || r.Index != index || r.Core.PID != pid {
				return false, fmt.Errorf("journal identity mismatch")
			}
			actual, e := identifyCore(pid)
			if e != nil || actual != r.Core {
				return false, fmt.Errorf("core identity changed")
			}
			if e = m.tunOwner(pid, name); e != nil {
				return false, e
			}
			return true, nil
		}
		if r.Name == name || r.Index == index {
			return false, fmt.Errorf("TUN already recorded by another inbound")
		}
	}
	return false, nil
}

// Bind a durable failover intent to the exact inbound, selected outbound and
// probe configuration, without storing credentials in plaintext in the journal.
func tunRecoverySignature(in ManagedInbound, s Settings, profiles []Profile) (string, error) {
	if strings.HasPrefix(in.Target, "group:") {
		group, err := guardedGroupFor(s, profiles, in.Target)
		if err != nil {
			return "", err
		}
		second := s.TestURL2
		if second == "" {
			second = defaultSecondURL(s.TestURL)
		}
		data, err := json.Marshal(struct {
			In                                     ManagedInbound
			Group                                  guardedGroup
			URL, URL2, Store, Cert, CertPath, Core string
		}{in, group, s.TestURL, second, s.CertificateStore, s.Certificate, s.CertificatePath, s.CorePath})
		if err != nil {
			return "", err
		}
		h := sha256.Sum256(data)
		return fmt.Sprintf("%x", h), nil
	}
	p, ok := findProfile(profiles, in.Target)
	if !ok || !p.Enabled {
		return "", fmt.Errorf("profile unavailable")
	}
	// Preserve signatures of pre-two-URL records on upgrade when the second
	// endpoint is the deterministic migration default. Custom endpoints are
	// included so changing them cannot silently transfer a downed TUN.
	var data []byte
	var e error
	second := s.TestURL2
	if second == "" {
		second = defaultSecondURL(s.TestURL)
	}
	if second == legacySecondURL326(s.TestURL) {
		data, e = json.Marshal(struct {
			In                               ManagedInbound
			Profile                          Profile
			URL, Store, Cert, CertPath, Core string
		}{in, p, s.TestURL, s.CertificateStore, s.Certificate, s.CertificatePath, s.CorePath})
	} else {
		data, e = json.Marshal(struct {
			In                                     ManagedInbound
			Profile                                Profile
			URL, URL2, Store, Cert, CertPath, Core string
		}{in, p, s.TestURL, second, s.CertificateStore, s.Certificate, s.CertificatePath, s.CorePath})
	}
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h), nil
}

// Accept both the 3.2.6 signature for the saved pair and a pre-3.2.6
// single-URL signature only when the second endpoint is the migration default.
func tunRecoverySignatureMatches(in ManagedInbound, s Settings, profiles []Profile, recorded string) (bool, error) {
	if recorded == "" {
		return false, nil
	}
	current, err := tunRecoverySignature(in, s, profiles)
	if err != nil {
		return false, err
	}
	if current == recorded {
		return true, nil
	}
	if !strings.HasPrefix(in.Target, "group:") && (s.TestURL2 == "" || s.TestURL2 == defaultSecondURL(s.TestURL)) {
		legacy := s
		legacy.TestURL2 = legacySecondURL326(s.TestURL)
		old, err := tunRecoverySignature(in, legacy, profiles)
		if err != nil {
			return false, err
		}
		return old == recorded, nil
	}
	return false, nil
}

func (m *tunMonitor) tunReplaceLocked(r tunRecoveryRecord) error {
	j, e := tunRecoveryRead(m.app.store.dir)
	if e != nil {
		return e
	}
	for i, v := range j.Records {
		if v.InboundID == r.InboundID {
			j.Records[i] = r
			return tunRecoveryWrite(m.app.store.dir, j)
		}
	}
	return fmt.Errorf("TUN recovery record disappeared")
}
func (m *tunMonitor) reconcileTunJournalLocked(saved Settings) {
	j, e := tunRecoveryRead(m.app.store.dir)
	if e != nil {
		log.Printf("TUN recovery journal: %v", e)
		return
	}
	profiles := m.app.store.profilesSnapshot()
	for _, r := range j.Records {
		var in ManagedInbound
		active := false
		for _, v := range effectiveInbounds(saved) {
			if v.ID == r.InboundID && v.Type == "tun" && v.Enabled && v.MonitorOutbound && v.InterfaceName == r.Name && guardTunShape(v) == nil {
				in = v
				active = true
				break
			}
		}
		actual, err := identifyCore(r.Core.PID)
		dead := errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) || (err == nil && actual != r.Core)
		if dead {
			// An intent is portable only within this boot and only to the exact same
			// configuration. Old / incomplete entries never authorize a new device.
			boot, be := os.ReadFile("/proc/sys/kernel/random/boot_id")
			matches, se := tunRecoverySignatureMatches(in, saved, profiles, r.Signature)
			if be != nil {
				continue
			}
			if !active || se != nil || !matches || strings.TrimSpace(string(boot)) != r.Core.Boot {
				if e = m.tunRemoveLocked(r.InboundID); e != nil {
					log.Printf("TUN recovery journal: %v", e)
				}
				continue
			}
			c, ok := m.candidateLocked(r.InboundID)
			if !ok {
				continue
			}
			if !c.up && !coreRunner.startupWasDownArmed(c.pid, r.InboundID, c.linkName) {
				continue
			}
			ident, ie := identifyCore(c.pid)
			if ie != nil || ident == r.Core || m.tunOwner(c.pid, c.linkName) != nil {
				continue
			}
			// Record the new owner and pending operation durably BEFORE touching it.
			r.Core = ident
			r.Index = c.index
			r.Pending = true
			if e = m.tunReplaceLocked(r); e != nil {
				log.Printf("TUN recovery transfer: %v", e)
				continue
			}
			if c.up {
				if e = m.change(r.Name, r.Index, false); e != nil {
					log.Printf("TUN recovery transfer: %v", e)
					continue
				}
			}
			r.Pending = false
			if e = m.tunReplaceLocked(r); e != nil {
				log.Printf("TUN recovery transfer: %v", e)
			}
			continue
		}
		if err != nil {
			log.Printf("TUN recovery: cannot verify core %d: %v", r.Core.PID, err)
			continue
		}
		iface, err := net.InterfaceByIndex(r.Index)
		if err != nil || iface.Name != r.Name {
			continue
		}
		if err = m.tunOwner(r.Core.PID, r.Name); err != nil {
			log.Printf("TUN recovery: cannot verify %s: %v", r.Name, err)
			continue
		}
		if r.Pending && active {
			matches, se := tunRecoverySignatureMatches(in, saved, profiles, r.Signature)
			if se != nil || !matches {
				active = false
			}
		}
		if r.Pending && active {
			if iface.Flags&net.FlagUp != 0 {
				if e = m.change(r.Name, r.Index, false); e != nil {
					log.Printf("TUN recovery pending: %v", e)
					continue
				}
			}
			r.Pending = false
			if e = m.tunReplaceLocked(r); e != nil {
				log.Printf("TUN recovery pending: %v", e)
			}
			continue
		}
		if iface.Flags&net.FlagUp != 0 {
			if e = m.tunRemoveLocked(r.InboundID); e != nil {
				log.Printf("TUN recovery journal: %v", e)
			}
			continue
		}
		if active {
			continue
		}
		if e = m.change(r.Name, r.Index, true); e != nil {
			log.Printf("TUN recovery: %s: %v", r.Name, e)
			continue
		}
		if e = m.tunRemoveLocked(r.InboundID); e != nil {
			log.Printf("TUN recovery journal: %v", e)
		}
	}
}

// Restore only an interface recorded for this exact running process. The
// entry's memory and ifindex alone are not durable ownership evidence.
func (m *tunMonitor) tunOwnedLockedForRestore(name string, index, pid int) (bool, error) {
	j, err := tunRecoveryRead(m.app.store.dir)
	if err != nil {
		return false, err
	}
	for _, r := range j.Records {
		if r.Name == name && r.Index == index && r.Core.PID == pid {
			return m.tunOwnedLocked(r.InboundID, name, index, pid)
		}
	}
	return false, fmt.Errorf("no matching TUN ownership record")
}

// Startup ownership requires matching dead prior cores on the
// same boot and links absent before launch.
func tunStartupDownCandidates(dir string, s Settings, profiles []Profile) ([]tunRecoveryRecord, error) {
	if dir == "" {
		return nil, nil
	}
	monitored := false
	for _, in := range effectiveInbounds(s) {
		if in.Type == "tun" && in.Enabled && in.MonitorOutbound {
			monitored = true
			break
		}
	}
	if !monitored {
		return nil, nil
	}
	j, e := tunRecoveryRead(dir)
	if e != nil {
		return nil, fmt.Errorf("cannot inspect TUN journal: %w", e)
	}
	if len(j.Records) == 0 {
		return nil, nil
	}
	boot, e := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if e != nil {
		return nil, e
	}
	ifaces, e := net.Interfaces()
	if e != nil {
		return nil, e
	}
	existing := map[string]bool{}
	for _, i := range ifaces {
		existing[i.Name] = true
	}
	var out []tunRecoveryRecord
	for _, r := range j.Records {
		if r.Core.Boot != strings.TrimSpace(string(boot)) || r.Signature == "" {
			continue
		}
		matching := false
		for _, in := range effectiveInbounds(s) {
			if in.ID != r.InboundID || in.Type != "tun" || !in.Enabled || !in.MonitorOutbound || in.InterfaceName != r.Name || guardTunShape(in) != nil {
				continue
			}
			matched, se := tunRecoverySignatureMatches(in, s, profiles, r.Signature)
			if se != nil {
				return nil, se
			}
			matching = matched
			break
		}
		if !matching {
			continue
		}
		if strings.ContainsAny(r.Name, ",= \t\r\n") {
			return nil, fmt.Errorf("invalid interface name for start-down")
		}
		actual, err := identifyCore(r.Core.PID)
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ESRCH) {
			return nil, fmt.Errorf("cannot verify previous core: %w", err)
		}
		if err == nil && actual == r.Core {
			return nil, fmt.Errorf("previous guarded core is still running")
		}
		if existing[r.Name] {
			return nil, fmt.Errorf("guarded TUN %s already exists", r.Name)
		}
		out = append(out, r)
	}
	return out, nil
}
