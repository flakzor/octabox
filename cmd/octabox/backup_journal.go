package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"
)

// EXPERIMENTAL: the undo record is authoritative until it is removed.
// Its directory entry must be durable before either target is touched.
const pairJournalName = ".pair-undo.json"
const pairLockName = ".pair-undo.lock"

// An OS lock prevents a separate startup/cleanup command from replaying an
// in-progress transaction. The lock file is never unlinked.
func lockPairTransaction(dir string) (*os.File, error) {
	fd, err := syscall.Open(filepath.Join(dir, pairLockName), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), pairLockName)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("некорректный файл блокировки транзакции")
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return nil, err
	}
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("хранилище занято другой транзакцией: %w", err)
	}
	return f, nil
}

type pairImage struct {
	Exists bool   `json:"exists"`
	Data   []byte `json:"data"`
}
type pairUndo struct {
	Version  int       `json:"version"`
	Settings pairImage `json:"settings"`
	Profiles pairImage `json:"profiles"`
}
type pairJournal struct {
	Payload json.RawMessage `json:"payload"`
	SHA256  string          `json:"sha256"`
}

func pairImageRead(path string) (pairImage, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return pairImage{}, nil
	}
	if e != nil {
		return pairImage{}, e
	}
	return pairImage{true, b}, nil
}
func syncConfigDir(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func pendingPairJournal(dir string) error {
	_, err := os.Lstat(filepath.Join(dir, pairJournalName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.New("требуется восстановление незавершённого сохранения; перезапустите панель")
}
func savePairJournal(dir string, undo pairUndo) error {
	if err := pendingPairJournal(dir); err != nil {
		return err
	}
	payload, err := json.Marshal(undo)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(payload)
	data, err := json.Marshal(pairJournal{payload, hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	if len(data) > 128<<20 {
		return errors.New("журнал восстановления слишком большой")
	}
	if err = atomicWrite(filepath.Join(dir, pairJournalName), data, 0600); err != nil {
		return err
	}
	return syncConfigDir(dir)
}
func restorePairImage(path string, img pairImage) error {
	now, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !img.Exists {
		if os.IsNotExist(err) {
			return nil
		}
		return os.Remove(path)
	}
	if err == nil && string(now) == string(img.Data) {
		return nil
	}
	return atomicWrite(path, img.Data, 0600)
}
func recoverPairJournal(dir string) error {
	path := filepath.Join(dir, pairJournalName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return fmt.Errorf("некорректный журнал восстановления")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var j pairJournal
	if err = json.Unmarshal(data, &j); err != nil {
		return fmt.Errorf("повреждён журнал восстановления: %w", err)
	}
	sum := sha256.Sum256(j.Payload)
	if j.SHA256 != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("контрольная сумма журнала не совпадает")
	}
	var u pairUndo
	if err = json.Unmarshal(j.Payload, &u); err != nil || u.Version != 1 {
		return fmt.Errorf("неизвестный формат журнала восстановления")
	}
	if err = restorePairImage(filepath.Join(dir, "settings.json"), u.Settings); err != nil {
		return fmt.Errorf("откат настроек: %w", err)
	}
	if err = restorePairImage(filepath.Join(dir, "profiles.json"), u.Profiles); err != nil {
		return fmt.Errorf("откат профилей: %w", err)
	}
	if err = syncConfigDir(dir); err != nil {
		return err
	}
	if err = os.Remove(path); err != nil {
		return err
	}
	// Both old files were synced before unlink: either a reappearing journal is
	// safely replayed, or the restored pair remains. Log unsupported dir sync.
	if err = syncConfigDir(dir); err != nil {
		log.Printf("предупреждение синхронизации каталога после отката: %v", err)
	}
	return nil
}
