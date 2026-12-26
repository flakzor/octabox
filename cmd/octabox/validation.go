package main

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var headerPattern = regexp.MustCompile(`^[!#$%&'*+.^_` + "`" + `|~0-9A-Za-z-]+$`)
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validServerHost(host string) error {
	if host == "" || host != strings.TrimSpace(host) {
		return fmt.Errorf("Server: укажите IP или DNS-имя без пробелов")
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	if strings.ContainsAny(host, ":/%[]@?#") || len(host) > 253 {
		return fmt.Errorf("Server: укажите IP или DNS-имя без порта, схемы и пути")
	}
	h := strings.TrimSuffix(host, ".")
	if h == "" {
		return fmt.Errorf("Server: пустое имя")
	}
	numeric := true
	for _, part := range strings.Split(h, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return fmt.Errorf("Server: некорректная DNS-метка")
		}
		for _, c := range part {
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
				return fmt.Errorf("Server: допустимы ASCII-имя DNS или IP; для IDN используйте punycode")
			}
			if !unicode.IsDigit(c) {
				numeric = false
			}
		}
	}
	if numeric && strings.Contains(h, ".") {
		return fmt.Errorf("Server: некорректный IPv4-адрес")
	}
	return nil
}
func validateProfileInput(p Profile) error {
	var server, sni, alpn string
	var port int
	switch p.Type {
	case "vmess":
		if p.VMess == nil {
			return fmt.Errorf("VMess: отсутствуют параметры")
		}
		v := p.VMess
		server, port, sni, alpn = v.Server, v.Port, v.SNI, v.ALPN
		if !uuidPattern.MatchString(v.UUID) {
			return fmt.Errorf("VMess UUID: ожидается формат xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx (цифры 0–9 и буквы a–f)")
		}
		if v.AlterID < 0 || v.AlterID > 65535 {
			return fmt.Errorf("VMess alterId: укажите целое число от 0 до 65535")
		}
	case "vless":
		if p.VLESS == nil {
			return fmt.Errorf("VLESS: отсутствуют параметры")
		}
		server, port, sni, alpn = p.VLESS.Server, p.VLESS.Port, p.VLESS.SNI, p.VLESS.ALPN
		if _, err := mkcpOptions(p.VLESS.Network, p.VLESS.Security, p.VLESS.Flow, p.VLESS.Extra); err != nil {
			return err
		}
		if !uuidPattern.MatchString(p.VLESS.UUID) {
			return fmt.Errorf("UUID: ожидается формат xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx")
		}
		if p.VLESS.Security == "reality" {
			if err := validateRealityFields(p.VLESS.PublicKey, p.VLESS.ShortID); err != nil {
				return err
			}
		}
	case "trojan":
		if p.Trojan == nil {
			return fmt.Errorf("Trojan: отсутствуют параметры")
		}
		server, port, sni, alpn = p.Trojan.Server, p.Trojan.Port, p.Trojan.SNI, p.Trojan.ALPN
		if _, err := mkcpOptions(p.Trojan.Network, p.Trojan.Security, "", p.Trojan.Extra); err != nil {
			return err
		}
		if p.Trojan.Security == "reality" {
			if err := validateRealityFields(p.Trojan.PublicKey, p.Trojan.ShortID); err != nil {
				return err
			}
		}
	case "anytls":
		if p.AnyTLS == nil {
			return fmt.Errorf("AnyTLS: отсутствуют параметры")
		}
		server, port, sni, alpn = p.AnyTLS.Server, p.AnyTLS.Port, p.AnyTLS.SNI, p.AnyTLS.ALPN
	case "tuic":
		if p.TUIC == nil {
			return fmt.Errorf("TUIC: отсутствуют параметры")
		}
		server, port, sni, alpn = p.TUIC.Server, p.TUIC.Port, p.TUIC.SNI, p.TUIC.ALPN
		if !uuidPattern.MatchString(p.TUIC.UUID) {
			return fmt.Errorf("TUIC UUID: ожидается формат xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx (цифры 0–9 и буквы a–f)")
		}
		if p.TUIC.Password == "" {
			return fmt.Errorf("TUIC Password: обязательный параметр")
		}
	case "hysteria2":
		if p.Hysteria2 == nil {
			return fmt.Errorf("Hysteria2: отсутствуют параметры")
		}
		server, port, sni, alpn = p.Hysteria2.Server, p.Hysteria2.Port, p.Hysteria2.SNI, p.Hysteria2.ALPN
		if p.Hysteria2.Ports != "" {
			port = 443
		}
	case "mieru":
		if p.Mieru == nil {
			return fmt.Errorf("Mieru: отсутствуют параметры")
		}
		server = p.Mieru.Server
		port = 443
	case "naive":
		if p.Naive == nil {
			return fmt.Errorf("Naive: отсутствуют параметры")
		}
		server, port, sni = p.Naive.Server, p.Naive.Port, p.Naive.SNI
		if err := validateCertificatePEM(p.Naive.Certificate); err != nil {
			return err
		}
		for name, value := range p.Naive.ExtraHeaders {
			if !headerPattern.MatchString(name) || strings.ContainsAny(value, "\r\n") {
				return fmt.Errorf("Extra Headers: некорректный заголовок")
			}
		}
	case "trusttunnel":
		if p.TrustTunnel == nil {
			return fmt.Errorf("TrustTunnel: отсутствуют параметры")
		}
		server, port, sni = p.TrustTunnel.Server, p.TrustTunnel.Port, p.TrustTunnel.SNI
		if err := validateCertificatePEM(p.TrustTunnel.Certificate); err != nil {
			return err
		}
	default:
		return fmt.Errorf("неизвестный тип профиля %q", p.Type)
	}
	if alpn != "" {
		for _, item := range strings.Split(alpn, ",") {
			item = strings.TrimSpace(item)
			if len(item) == 0 || len(item) > 255 {
				return fmt.Errorf("ALPN: каждое значение должно содержать от 1 до 255 ASCII-символов")
			}
			for _, c := range []byte(item) {
				if c < 0x21 || c > 0x7e {
					return fmt.Errorf("ALPN: допускаются печатные ASCII-символы без пробелов")
				}
			}
		}
	}
	if err := validServerHost(server); err != nil {
		return err
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("Port: допустим диапазон 1–65535")
	}
	if sni != "" {
		if err := validServerHost(sni); err != nil {
			return fmt.Errorf("SNI: %w", err)
		}
	}
	return nil
}

func validateCertificatePEM(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	rest := []byte(value)
	count := 0
	for len(strings.TrimSpace(string(rest))) > 0 {
		block, next := pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return fmt.Errorf("CA Certificate: ожидается сертификат PEM")
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return fmt.Errorf("CA Certificate: некорректный сертификат")
		}
		count++
		rest = next
	}
	if count == 0 {
		return fmt.Errorf("CA Certificate: ожидается сертификат PEM")
	}
	return nil
}

func validateRealityFields(key, short string) error {
	if key == "" {
		return fmt.Errorf("REALITY Public Key: обязательный параметр")
	}
	var decoded []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		decoded, err = enc.DecodeString(key)
		if err == nil {
			break
		}
	}
	if err != nil || len(decoded) != 32 {
		return fmt.Errorf("REALITY Public Key: ожидается base64 ключ длиной 32 байта")
	}
	if len(short) > 16 || len(short)%2 != 0 {
		return fmt.Errorf("REALITY Short ID: до 16 шестнадцатеричных символов, чётная длина")
	}
	if _, err = hex.DecodeString(short); err != nil {
		return fmt.Errorf("REALITY Short ID: ожидаются шестнадцатеричные символы")
	}
	return nil
}

// Restrict probes to unambiguous HTTP(S) URLs before constructing SOCKS requests.
func validateTestURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(raw, "\r\n\t ") {
		return fmt.Errorf("URL проверки: укажите полный HTTP(S)-адрес без логина и фрагмента, например https://example.com/check")
	}
	if len(u.Hostname()) > 255 {
		return fmt.Errorf("URL проверки: слишком длинное имя сервера")
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return fmt.Errorf("URL проверки: порт должен быть от 1 до 65535")
		}
	}
	return nil
}
