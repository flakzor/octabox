package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// enableInstalledAutostart preserves unknown settings from newer releases.
func enableInstalledAutostart(dir string) error {
	path := filepath.Join(dir, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	var settings map[string]json.RawMessage
	if err = json.Unmarshal(data, &settings); err != nil || settings == nil {
		return fmt.Errorf("invalid settings.json")
	}
	settings["autoStart"] = json.RawMessage("true")
	data, err = json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, append(data, '\n'), 0600)
}
