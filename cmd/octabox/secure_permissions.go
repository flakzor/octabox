package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// Do not follow symlinks to files outside the configuration directory.
func secureConfigPermissions(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return fmt.Errorf("защита каталога конфигурации: %w", err)
	}
	for _, name := range []string{"settings.json", "profiles.json", "config.json", "password.hash", "token", pairJournalName, pairLockName} {
		p := filepath.Join(dir, name)
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("необычный файл конфигурации %s: ожидается обычный файл, ссылки не поддерживаются", p)
		}
		if err = os.Chmod(p, 0600); err != nil {
			return fmt.Errorf("защита %s: %w", p, err)
		}
	}
	return nil
}
