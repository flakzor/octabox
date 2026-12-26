package main

import "fmt"

// Set by the Ubuntu build; the default preserves Keenetic behavior.
var distribution = "keenetic"

func isUbuntu() bool { return distribution == "ubuntu" }
func configDirDefault() string {
	if isUbuntu() {
		return "/etc/octabox"
	}
	return "/opt/etc/octabox"
}
func corePathDefault() string {
	if isUbuntu() {
		return "/usr/libexec/octabox/sing-box-extended"
	}
	return "/opt/libexec/octabox/sing-box-extended"
}
func logPathDefault() string {
	if isUbuntu() {
		return "/var/log/octabox/octabox.log"
	}
	return "/opt/var/log/octabox.log"
}
func pidPathDefault() string {
	if isUbuntu() {
		return "/run/octabox/core.pid"
	}
	return "/opt/var/run/octabox-core.pid"
}
func updateDirDefault() string {
	if isUbuntu() {
		return "/var/lib/octabox-update"
	}
	return updateDir
}
func updateHelperDefault() string {
	if isUbuntu() {
		return "/usr/libexec/octabox/install-update"
	}
	return updateHelper
}
func validatePlatformInbounds(s Settings) error {
	if isUbuntu() {
		for _, in := range effectiveInbounds(s) {
			if in.Type == "tun" {
				return fmt.Errorf("резервная копия или настройки содержат TUN; Ubuntu-версия поддерживает только SOCKS5. Настройки не изменены")
			}
		}
	}
	return nil
}

func pendingPackageName() string {
	if isUbuntu() {
		return "pending.deb"
	}
	return "pending.ipk"
}
