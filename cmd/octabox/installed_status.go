package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The running executable can refer to a deleted inode after opkg upgrade.
func installedPanelVersion() (string, bool) {
	path := "/opt/sbin/octabox"
	if isUbuntu() {
		path = "/usr/sbin/octabox"
	}
	running, err := os.Stat("/proc/self/exe")
	if err != nil {
		return "", false
	}
	installed, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if os.SameFile(running, installed) {
		return version, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "-version").Output()
	if err != nil {
		return "", true
	}
	line := strings.TrimSpace(string(output))
	const prefix = "octabox "
	if !strings.HasPrefix(line, prefix) {
		return "", true
	}
	return strings.TrimPrefix(line, prefix), true
}
