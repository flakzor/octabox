package main

// Durable write-ahead journal for optional Keenetic t2s link management.
import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type t2sGuardRecord struct {
	InboundID string `json:"inbound_id"`
	Name      string `json:"name"`
	Index     int    `json:"index"`
	BootID    string `json:"boot_id"`
	AutoKey   string `json:"auto_key,omitempty"`
}

type t2sGuardJournal struct {
	Version int              `json:"version"`
	Records []t2sGuardRecord `json:"records"`
}

var t2sGuardName = regexp.MustCompile(`^t2s[0-9]+$`)

func (j t2sGuardJournal) validate() error {
	if j.Version != 1 {
		return fmt.Errorf("unknown journal version")
	}
	ids, names, indices := map[string]bool{}, map[string]bool{}, map[int]bool{}
	for _, r := range j.Records {
		if r.InboundID == "" || (!t2sGuardName.MatchString(r.Name) || len(r.Name) > 15) || r.Index < 1 || strings.TrimSpace(r.BootID) == "" {
			return fmt.Errorf("invalid journal record")
		}
		if ids[r.InboundID] || names[r.Name] || indices[r.Index] {
			return fmt.Errorf("duplicate journal record")
		}
		ids[r.InboundID], names[r.Name], indices[r.Index] = true, true, true
	}
	return nil
}

func t2sJournalRead(dir string) (t2sGuardJournal, error) {
	j := t2sGuardJournal{}
	b, err := os.ReadFile(filepath.Join(dir, "t2s-guard-journal.json"))
	if os.IsNotExist(err) {
		return t2sGuardJournal{Version: 1}, nil
	}
	if err != nil {
		return t2sGuardJournal{}, err
	}
	if len(b) > 65536 {
		return t2sGuardJournal{}, fmt.Errorf("journal too large")
	}
	if err = json.Unmarshal(b, &j); err != nil {
		return t2sGuardJournal{}, err
	}
	if err = j.validate(); err != nil {
		return t2sGuardJournal{}, err
	}
	return j, nil
}

func t2sJournalWrite(dir string, j t2sGuardJournal) error {
	if err := j.validate(); err != nil {
		return err
	}
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(dir, "t2s-guard-journal.json"), append(b, '\n'), 0600); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Monitor journal access is serialized by tunMonitor.mu and settingsMu.
func t2sBootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return "", fmt.Errorf("empty boot id")
	}
	return id, nil
}
func (m *tunMonitor) t2sOwnedLocked(id, name string, index int) (bool, error) {
	j, err := t2sJournalRead(m.app.store.dir)
	if err != nil {
		return false, err
	}
	boot, err := t2sBootID()
	if err != nil {
		return false, err
	}
	for _, r := range j.Records {
		if r.InboundID == id {
			if r.Name != name || r.Index != index || r.BootID != boot {
				return false, fmt.Errorf("journal interface identity mismatch")
			}
			return true, nil
		}
		if r.Name == name || r.Index == index {
			return false, fmt.Errorf("interface already owned by another inbound")
		}
	}
	return false, nil
}
func (m *tunMonitor) t2sRecordLocked(id, name string, index int, in ManagedInbound) error {
	j, err := t2sJournalRead(m.app.store.dir)
	if err != nil {
		return err
	}
	boot, err := t2sBootID()
	if err != nil {
		return err
	}
	key := ""
	if in.MonitorAuto {
		key = t2sAutoBindingKey(in)
	}
	j.Records = append(j.Records, t2sGuardRecord{InboundID: id, Name: name, Index: index, BootID: boot, AutoKey: key})
	return t2sJournalWrite(m.app.store.dir, j)
}
func (m *tunMonitor) t2sRemoveLocked(id string) error {
	j, err := t2sJournalRead(m.app.store.dir)
	if err != nil {
		return err
	}
	kept := j.Records[:0]
	for _, r := range j.Records {
		if r.InboundID != id {
			kept = append(kept, r)
		}
	}
	j.Records = kept
	return t2sJournalWrite(m.app.store.dir, j)
}

// For a disabled/removed/retargeted monitor, undo only a recorded transition on
// the same boot and interface. On identity mismatch, leave it for inspection.
func (m *tunMonitor) reconcileT2SJournalLocked(saved Settings) {
	j, err := t2sJournalRead(m.app.store.dir)
	if err != nil {
		log.Printf("t2s journal: %v", err)
		return
	}
	boot, err := t2sBootID()
	if err != nil {
		log.Printf("t2s journal: %v", err)
		return
	}
	for _, r := range j.Records {
		if r.BootID != boot { // A previous-boot interface instance cannot be ours.
			if err = m.t2sRemoveLocked(r.InboundID); err != nil {
				log.Printf("t2s journal: %v", err)
			}
			continue
		}
		active := false
		for _, in := range effectiveInbounds(saved) {
			if in.ID == r.InboundID && in.Type == "socks" && in.Enabled && in.MonitorOutbound && ((!in.MonitorAuto && r.AutoKey == "" && in.MonitorInterface == r.Name) || (in.MonitorAuto && r.AutoKey != "" && r.AutoKey == t2sAutoBindingKey(in))) {
				active = true
				break
			}
		}
		iface, err := net.InterfaceByIndex(r.Index)
		if err != nil || iface.Name != r.Name {
			log.Printf("t2s journal: identity mismatch %s", r.Name)
			continue
		}
		if iface.Flags&net.FlagUp != 0 {
			if err = m.t2sRemoveLocked(r.InboundID); err != nil {
				log.Printf("t2s journal: %v", err)
			}
			continue
		}
		if active {
			continue
		}
		if err = m.change(r.Name, r.Index, true); err != nil {
			log.Printf("t2s restore %s: %v", r.Name, err)
			continue
		}
		if err = m.t2sRemoveLocked(r.InboundID); err != nil {
			log.Printf("t2s journal: %v", err)
		}
	}
}
