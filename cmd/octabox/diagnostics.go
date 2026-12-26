package main

import (
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
)

// An allowlist, not regex-based redaction: never include raw logs, configuration,
// names, addresses, credentials, links, interface names, or arbitrary error text.
func (a *App) diagnostics(w http.ResponseWriter, r *http.Request) {
	s, profiles := a.store.Snapshot()
	running, _, _, lastErr := coreRunner.Running()
	installed, pending := installedPanelVersion()
	in := effectiveInbounds(s)
	tun, socks, enabled := 0, 0, 0
	for _, v := range in {
		if v.Enabled {
			enabled++
		}
		switch v.Type {
		case "tun":
			tun++
		case "socks":
			socks++
		}
	}
	_, tunErr := os.Stat("/dev/net/tun")
	logs, err := tailFile(s.LogFile, 300)
	counts := map[string]int{"warning": 0, "error": 0, "unsupportedSocksCommand": 0, "connectionClosed": 0}
	if err == nil {
		for _, line := range strings.Split(logs, "\n") {
			v := strings.ToLower(line)
			if strings.Contains(v, "warn") {
				counts["warning"]++
			}
			if strings.Contains(v, "error") || strings.Contains(v, "fatal") || strings.Contains(v, "panic") {
				counts["error"]++
			}
			if strings.Contains(v, "socks5: unsupported command") {
				counts["unsupportedSocksCommand"]++
			}
			if strings.Contains(v, "connection download closed") {
				counts["connectionClosed"]++
			}
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="octabox-diagnostics.json"`)
	writeJSON(w, 200, map[string]interface{}{"format": "octabox-diagnostics-v1", "privacy": "Только агрегированные данные. Исходные журналы, адреса, имена, пароли и ключи не включены.", "runningVersion": version, "installedVersion": installed, "panelRestartRequired": pending, "platform": fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH), "coreRunning": running, "coreHasLastError": lastErr != "", "tunDeviceAvailable": tunErr == nil, "profileCount": len(profiles), "inboundCount": len(in), "enabledInboundCount": enabled, "tunCount": tun, "socksCount": socks, "logLevel": s.LogLevel, "logCountsLast300Lines": counts, "logReadable": err == nil})
}
