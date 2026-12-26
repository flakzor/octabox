package main

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
)

var encryptionPadding = regexp.MustCompile(`^[0-9]+-[0-9]+-[0-9]+$`)

// Matches the syntax accepted by the bundled core; avoids reporting key material in errors.
func validateVLESSEncryption(raw string) error {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) < 4 || parts[0] != "mlkem768x25519plus" {
		return fmt.Errorf("неверный формат или неподдерживаемый алгоритм")
	}
	if parts[1] != "native" && parts[1] != "xorpub" && parts[1] != "random" {
		return fmt.Errorf("неизвестный режим")
	}
	if parts[2] != "0rtt" && parts[2] != "1rtt" {
		return fmt.Errorf("ожидается 0rtt или 1rtt")
	}
	padding := true
	keys := 0
	for _, part := range parts[3:] {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("пустой компонент")
		}
		if padding && len(part) < 20 && encryptionPadding.MatchString(part) {
			continue
		}
		b, err := base64.RawURLEncoding.DecodeString(part)
		if err != nil || (len(b) != 32 && len(b) != 1184) {
			return fmt.Errorf("неверный публичный ключ или padding")
		}
		keys++
		padding = false
	}
	if keys == 0 {
		return fmt.Errorf("не указан публичный ключ")
	}
	return nil
}
