package main

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Aliases with conflicting values are never silently resolved by map iteration.
func strictLinkQuery(raw string, aliases map[string]string) (url.Values, error) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return nil, fmt.Errorf("некорректные параметры ссылки: %w", err)
	}
	seen := map[string]string{}
	for key, values := range q {
		canon := key
		if name, ok := aliases[key]; ok {
			canon = name
		}
		for _, v := range values {
			if prior, ok := seen[canon]; ok && prior != v {
				return nil, fmt.Errorf("противоречивые значения %s", canon)
			}
			seen[canon] = v
			if canon == "insecure" && v != "1" && v != "0" && !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
				return nil, fmt.Errorf("некорректный insecure %q", v)
			}
		}
	}
	return q, nil
}

var tlsLinkAliases = map[string]string{"sni": "sni", "peer": "sni", "insecure": "insecure", "allowInsecure": "insecure", "skip-cert-verify": "insecure"}

func profileWarnings(p Profile) []string {
	if p.Type == "hysteria2" && p.Hysteria2 != nil && p.Hysteria2.Fingerprint != "" {
		return []string{"Fingerprint (fp) из ссылки сохранён, но для Hysteria2 не применяется: используемое ядро не поддерживает uTLS в QUIC. Будет использован стандартный TLS-клиент; соединение с сервером не гарантируется."}
	}
	var extra map[string]string
	network := ""
	security := ""
	switch p.Type {
	case "vless":
		if p.VLESS != nil {
			extra = p.VLESS.Extra
			network = p.VLESS.Network
			security = p.VLESS.Security
		}
	case "trojan":
		if p.Trojan != nil {
			extra = p.Trojan.Extra
			network = p.Trojan.Network
			security = p.Trojan.Security
		}
	case "anytls":
		if p.AnyTLS != nil {
			extra = p.AnyTLS.Extra
		}
	case "naive":
		if p.Naive != nil {
			extra = p.Naive.Extra
		}
	}
	var unknown []string
	for key := range extra {
		if extra[key] == "" {
			continue
		}
		if key == "support-x25519mlkem768" && security == "reality" && (p.Type == "vless" || p.Type == "trojan") {
			val := strings.ToLower(strings.TrimSpace(extra[key]))
			if val == "true" || val == "false" || val == "1" || val == "0" {
				continue
			}
		}
		// These explicit values request no extra behavior in these contexts.
		// Preserve the original link but do not report inactive options as unsupported.
		if (p.Type == "vless" || p.Type == "trojan") && strings.TrimSpace(extra[key]) == "none" {
			if key == "headerType" && (network == "" || network == "tcp") {
				continue
			}
			if key == "echForceQuery" && security == "reality" {
				continue
			}
		}
		// SpiderX is retained for export but is not implemented by the bundled core.
		// The user chose to hide this specific informational warning only.
		if key == "spx" && (p.Type == "vless" || p.Type == "trojan") {
			continue
		}
		if key == "encryption" && (extra[key] == "none" || (p.Type == "vless" && validateVLESSEncryption(strings.TrimSpace(extra[key])) == nil)) {
			continue
		}
		if (p.Type == "vless" || p.Type == "trojan") && network == "xhttp" && (key == "xhttp_extra" || key == "extra" || key == "x_padding_bytes") {
			continue
		}
		if (p.Type == "vless" || p.Type == "trojan") && (network == "mkcp" || network == "kcp") {
			if (key == "fm" || key == "finalmask" || key == "finalMask") && validateEmptyLegacyMask(extra) == nil {
				continue
			}
			switch key {
			case "kcp_seed", "seed", "headerType", "kcp_header_type", "kcp_mtu", "kcp_tti", "kcp_uplink", "kcp_downlink", "kcp_read_buffer", "kcp_write_buffer", "kcp_congestion":
				continue
			}
		}
		if p.Type == "naive" && key == "ech" {
			continue
		}
		unknown = append(unknown, key)
	}
	if network == "xhttp" {
		if decoded, err := decodeXHTTPExtraJSON(extra); err == nil && decoded != nil {
			var collect func(map[string]interface{}, map[string]xhttpField, string)
			collect = func(obj map[string]interface{}, fields map[string]xhttpField, prefix string) {
				for name, value := range obj {
					known := false
					for key, field := range fields {
						if name == key || name == field.alias {
							known = true
							break
						}
					}
					if strings.HasSuffix(prefix, "download.") && (name == "server" || name == "server_port" || name == "detour" || name == "tls") {
						known = true
					}
					if !known {
						unknown = append(unknown, prefix+name)
						continue
					}
					if child, ok := value.(map[string]interface{}); ok {
						if name == "xmux" {
							collect(child, xhttpXmuxFields, prefix+name+".")
						} else if name == "download" {
							collect(child, xhttpBaseFields, prefix+name+".")
						}
					}
				}
			}
			topFields := make(map[string]xhttpField, len(xhttpBaseFields)+1)
			for key, field := range xhttpBaseFields {
				topFields[key] = field
			}
			topFields["mode"] = xhttpField{"mode", xhttpString}
			collect(decoded, topFields, "extra.")
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return []string{"Параметры сохранены в профиле, но не поддерживаются конфигурацией ядра: " + strings.Join(unknown, ", ") + ". Повторное применение или перезапуск этого не изменит."}
}
