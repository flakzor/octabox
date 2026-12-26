package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type coreIdentity struct {
	PID    int    `json:"pid"`
	Start  string `json:"start"`
	Boot   string `json:"boot"`
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

func identifyCore(pid int) (coreIdentity, error) {
	var id coreIdentity
	if pid < 2 {
		return id, fmt.Errorf("недопустимый PID")
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return id, err
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return id, err
	}
	i := strings.LastIndexByte(string(data), ')')
	if i < 0 {
		return id, fmt.Errorf("некорректный /proc stat")
	}
	fields := strings.Fields(string(data[i+1:]))
	if len(fields) < 20 {
		return id, fmt.Errorf("неполный /proc stat")
	}
	if fields[0] == "Z" {
		return id, os.ErrNotExist
	}
	info, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return id, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return id, fmt.Errorf("неизвестный тип stat")
	}
	return coreIdentity{PID: pid, Start: fields[19], Boot: strings.TrimSpace(string(boot)), Device: uint64(st.Dev), Inode: st.Ino}, nil
}
func recordCoreIdentity(path string, pid int) error {
	id, err := identifyCore(pid)
	if err != nil {
		return err
	}
	b, err := json.Marshal(id)
	if err != nil {
		return err
	}
	if err = atomicWrite(path+".identity", b, 0600); err != nil {
		return err
	}
	return atomicWrite(path, []byte(fmt.Sprintf("%d\n", pid)), 0600)
}
func stopRecordedOrphan(dir string) error {
	// A pending journal must be recovered before reading the PID-file setting.
	// Never replay an operation that another process is still writing.
	_, journalErr := os.Lstat(filepath.Join(dir, pairJournalName))
	if journalErr == nil {
		if err := secureConfigPermissions(dir); err != nil {
			return err
		}
		lock, err := lockPairTransaction(dir)
		if err != nil {
			return err
		}
		defer lock.Close()
		if err := recoverPairJournal(dir); err != nil {
			return fmt.Errorf("восстановление перед остановкой ядра: %w", err)
		}
	} else if !os.IsNotExist(journalErr) {
		return journalErr
	}
	settings := DefaultSettings()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err = json.Unmarshal(b, &settings); err != nil {
			return err
		}
	}
	return stopRecordedCore(settings.CorePidFile)
}
func stopRecordedCore(path string) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid < 2 {
		return fmt.Errorf("недопустимый PID ядра в %s; процесс не остановлен", path)
	}
	_, processErr := identifyCore(pid)
	if errors.Is(processErr, os.ErrNotExist) || errors.Is(processErr, syscall.ESRCH) {
		_ = os.Remove(path)
		_ = os.Remove(path + ".identity")
		return nil
	}
	if processErr != nil {
		return fmt.Errorf("не удалось проверить PID %d: %w", pid, processErr)
	}
	raw, err := os.ReadFile(path + ".identity")
	if err != nil {
		return fmt.Errorf("нет подтверждения личности ядра PID %d; проверьте процесс вручную", pid)
	}
	var expected coreIdentity
	if json.Unmarshal(raw, &expected) != nil || expected.PID != pid {
		return fmt.Errorf("неверное подтверждение PID ядра; процесс не остановлен")
	}
	valid := func() (bool, error) {
		actual, e := identifyCore(pid)
		if errors.Is(e, os.ErrNotExist) || errors.Is(e, syscall.ESRCH) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		return actual == expected, nil
	}
	ok, err := valid()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("PID %d не совпадает с сохранённым ядром или уже завершён; процесс не остановлен", pid)
	}
	// Signal the exact process rather than a potentially reused process group.
	if err = syscall.Kill(pid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
		return err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		ok, err = valid()
		if err != nil {
			return err
		}
		if !ok {
			_ = os.Remove(path)
			_ = os.Remove(path + ".identity")
			return nil
		}
	}
	ok, err = valid()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if err = syscall.Kill(pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		ok, err = valid()
		if err != nil {
			return err
		}
		if !ok {
			_ = os.Remove(path)
			_ = os.Remove(path + ".identity")
			return nil
		}
	}
	return fmt.Errorf("ядро PID %d не завершилось", pid)
}
