package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func profileTag(p Profile) string {
	return "profile-" + p.ID
}

func targetTag(settings Settings, profiles []Profile, target string) (string, error) {
	if strings.HasPrefix(target, "group:") {
		for _, g := range settings.Groups {
			if target == "group:"+g.ID {
				return "fallback-" + g.ID, nil
			}
		}
		return "", fmt.Errorf("группа не найдена")
	}
	switch target {
	case "", "direct":
		return "direct", nil
	case "block":
		return "block", nil
	}
	for _, p := range profiles {
		if p.ID == target {
			if !p.Enabled {
				return "", fmt.Errorf("профиль %q выключен", p.Name)
			}
			return profileTag(p), nil
		}
	}
	return "", fmt.Errorf("профиль с id %q не найден", target)
}

func tlsOptions(enabled bool, serverName, alpn string, insecure bool, certificate string) map[string]interface{} {
	tls := map[string]interface{}{
		"enabled": enabled,
	}
	if serverName != "" {
		tls["server_name"] = serverName
	}
	if alpn != "" {
		var list []string
		for _, item := range strings.Split(alpn, ",") {
			if item = strings.TrimSpace(item); item != "" {
				list = append(list, item)
			}
		}
		if len(list) > 0 {
			tls["alpn"] = list
		}
	}
	if insecure {
		tls["insecure"] = true
	}
	if certificate = strings.TrimSpace(certificate); certificate != "" {
		tls["certificate"] = []string{certificate}
	}
	return tls
}

func validateFingerprint(v string) error {
	switch v {
	case "", "chrome", "firefox", "edge", "safari", "360", "qq", "ios", "android", "random", "randomized", "chrome_psk", "chrome_psk_shuffle", "chrome_padding_psk_shuffle", "chrome_pq", "chrome_pq_psk":
		return nil
	default:
		return fmt.Errorf("неизвестный uTLS fingerprint %q", v)
	}
}

func buildVLESSOutbound(p Profile) (map[string]interface{}, error) {
	o := p.VLESS
	if o == nil {
		return nil, fmt.Errorf("%s: нет параметров VLESS", p.Name)
	}
	if o.Server == "" || o.Port < 1 || o.Port > 65535 || o.UUID == "" {
		return nil, fmt.Errorf("%s: проверьте server, port и UUID", p.Name)
	}
	out := map[string]interface{}{
		"type":        "vless",
		"tag":         profileTag(p),
		"server":      o.Server,
		"server_port": o.Port,
		"uuid":        o.UUID,
	}
	switch o.Security {
	case "", "none", "tls", "reality":
	default:
		return nil, fmt.Errorf("%s: неподдерживаемый security %q; TLS не отключён автоматически", p.Name, o.Security)
	}
	if encryption := strings.TrimSpace(o.Extra["encryption"]); encryption != "" && encryption != "none" {
		if err := validateVLESSEncryption(encryption); err != nil {
			return nil, fmt.Errorf("%s: VLESS encryption: %w", p.Name, err)
		}
		out["encryption"] = encryption
	}
	if o.Security == "reality" && o.Fingerprint == "" {
		return nil, fmt.Errorf("%s: для REALITY требуется uTLS fingerprint", p.Name)
	}
	switch o.Flow {
	case "", "xtls-rprx-vision":
	default:
		return nil, fmt.Errorf("%s: неподдерживаемый flow %q", p.Name, o.Flow)
	}
	if o.Flow != "" {
		if o.Security != "tls" && o.Security != "reality" {
			return nil, fmt.Errorf("%s: Vision требует TLS или REALITY; security None несовместим", p.Name)
		}
		out["flow"] = o.Flow
	}
	if o.Security == "tls" || o.Security == "reality" {
		tls := tlsOptions(true, o.SNI, o.ALPN, o.Insecure, "")
		if o.Fingerprint != "" {
			if err := validateFingerprint(o.Fingerprint); err != nil {
				return nil, fmt.Errorf("%s: %w", p.Name, err)
			}
			tls["utls"] = map[string]interface{}{"enabled": true, "fingerprint": o.Fingerprint}
		}
		if o.Security == "reality" {
			if o.PublicKey == "" {
				return nil, fmt.Errorf("%s: для REALITY нужен public key (pbk)", p.Name)
			}
			reality := map[string]interface{}{"enabled": true, "public_key": o.PublicKey, "short_id": o.ShortID}
			if raw := strings.TrimSpace(o.Extra["support-x25519mlkem768"]); raw != "" {
				var enabled bool
				switch strings.ToLower(raw) {
				case "true", "1":
					enabled = true
				case "false", "0":
					enabled = false
				default:
					return nil, fmt.Errorf("%s: support-x25519mlkem768 должен быть true, false, 1 или 0", p.Name)
				}
				reality["support_x25519mlkem768"] = enabled
			}
			tls["reality"] = reality
		}
		out["tls"] = tls
	}
	switch o.Network {
	case "", "tcp":
	case "ws":
		ws := map[string]interface{}{}
		if o.Path != "" {
			ws["path"] = o.Path
		}
		if o.Host != "" {
			ws["headers"] = map[string]interface{}{"Host": o.Host}
		}
		out["transport"] = map[string]interface{}{"type": "ws", "path": ws["path"], "headers": ws["headers"]}
		if o.Path == "" {
			delete(out["transport"].(map[string]interface{}), "path")
		}
		if o.Host == "" {
			delete(out["transport"].(map[string]interface{}), "headers")
		}
	case "grpc":
		tr := map[string]interface{}{"type": "grpc"}
		if o.ServiceName != "" {
			tr["service_name"] = o.ServiceName
		}
		out["transport"] = tr
	case "http", "h2":
		tr := map[string]interface{}{"type": "http"}
		if o.Host != "" {
			tr["host"] = strings.Split(o.Host, ",")
		}
		if o.Path != "" {
			tr["path"] = o.Path
		}
		out["transport"] = tr
	case "xhttp":
		tr := map[string]interface{}{"type": "xhttp"}
		if o.Host != "" {
			tr["host"] = o.Host
		}
		if o.Path != "" {
			tr["path"] = o.Path
		}
		if o.Mode != "" {
			tr["mode"] = o.Mode
		}
		extra, err := xhttpTransportOptions(o)
		if err != nil {
			return nil, fmt.Errorf("%s: xhttp extra: %w", p.Name, err)
		}
		if value, ok := extra["mode"]; ok {
			extraMode := value.(string)
			if o.Mode != "" && extraMode != "" && o.Mode != extraMode {
				return nil, fmt.Errorf("%s: XHTTP mode в профиле и extra различается", p.Name)
			}
			if extraMode == "" {
				delete(extra, "mode")
			}
		}
		for k, v := range extra {
			tr[k] = v
		}
		mode := o.Mode
		if value, ok := tr["mode"].(string); ok {
			mode = value
		}
		switch mode {
		case "", "auto", "packet-up", "stream-up", "stream-one":
		default:
			return nil, fmt.Errorf("%s: неподдерживаемый xhttp mode %q", p.Name, mode)
		}
		if _, exists := tr["download"]; exists && mode == "stream-one" {
			return nil, fmt.Errorf("%s: xhttp download несовместим с stream-one", p.Name)
		}
		if err := validateXHTTPModeOptions(mode, tr); err != nil {
			return nil, fmt.Errorf("%s: xhttp: %w", p.Name, err)
		}
		if download, ok := tr["download"].(map[string]interface{}); ok {
			if err := validateXHTTPModeOptions(mode, download); err != nil {
				return nil, fmt.Errorf("%s: xhttp download: %w", p.Name, err)
			}
		}
		out["transport"] = tr
	case "mkcp", "kcp":
		tr, err := mkcpOptions(o.Network, o.Security, o.Flow, o.Extra)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		out["transport"] = tr
	case "httpupgrade":
		tr := map[string]interface{}{"type": "httpupgrade"}
		if o.Host != "" {
			tr["host"] = o.Host
		}
		if o.Path != "" {
			tr["path"] = o.Path
		}
		out["transport"] = tr
	default:
		return nil, fmt.Errorf("%s: неподдерживаемый transport %q", p.Name, o.Network)
	}
	return out, nil
}

// XHTTP share links carry their advanced options in the Xray-compatible
// base64url JSON "extra" parameter. sing-box accepts a subset of those fields
// and uses snake_case names; Xray clients commonly write camelCase aliases.
// Unknown fields are kept in the profile/share link but are not emitted into
// sing-box configuration (matching sing-box's own VLESS link parser).
type xhttpValueKind int

const (
	xhttpString xhttpValueKind = iota
	xhttpBool
	xhttpClientInt
	xhttpRange
	xhttpHeaders
	xhttpXmux
	xhttpList
	xhttpDownload
)

type xhttpField struct {
	alias string
	kind  xhttpValueKind
}

var xhttpBaseFields = map[string]xhttpField{
	"host":                     {"host", xhttpString},
	"path":                     {"path", xhttpString},
	"headers":                  {"headers", xhttpHeaders},
	"domain_strategy":          {"domainStrategy", xhttpString},
	"trusted_x_forwarded_for":  {"trustedXForwardedFor", xhttpList},
	"congestion_controller":    {"congestionController", xhttpString},
	"cwnd":                     {"cwnd", xhttpClientInt},
	"download":                 {"download", xhttpDownload},
	"x_padding_bytes":          {"xPaddingBytes", xhttpRange},
	"x_padding_obfs_mode":      {"xPaddingObfsMode", xhttpBool},
	"x_padding_key":            {"xPaddingKey", xhttpString},
	"x_padding_header":         {"xPaddingHeader", xhttpString},
	"x_padding_placement":      {"xPaddingPlacement", xhttpString},
	"x_padding_method":         {"xPaddingMethod", xhttpString},
	"no_grpc_header":           {"noGRPCHeader", xhttpBool},
	"no_sse_header":            {"noSSEHeader", xhttpBool},
	"sc_max_each_post_bytes":   {"scMaxEachPostBytes", xhttpRange},
	"sc_min_posts_interval_ms": {"scMinPostsIntervalMs", xhttpRange},
	"sc_max_buffered_posts":    {"scMaxBufferedPosts", xhttpClientInt},
	"sc_stream_up_server_secs": {"scStreamUpServerSecs", xhttpRange},
	"server_max_header_bytes":  {"serverMaxHeaderBytes", xhttpClientInt},
	"uplink_http_method":       {"uplinkHTTPMethod", xhttpString},
	"uplink_data_placement":    {"uplinkDataPlacement", xhttpString},
	"uplink_data_key":          {"uplinkDataKey", xhttpString},
	"uplink_chunk_size":        {"uplinkChunkSize", xhttpRange},
	"session_placement":        {"sessionPlacement", xhttpString},
	"session_key":              {"sessionKey", xhttpString},
	"session_id_table":         {"sessionIDTable", xhttpString},
	"session_id_length":        {"sessionIDLength", xhttpRange},
	"seq_placement":            {"seqPlacement", xhttpString},
	"seq_key":                  {"seqKey", xhttpString},
	"xmux":                     {"xmux", xhttpXmux},
}

var xhttpXmuxFields = map[string]xhttpField{
	"max_concurrency":     {"maxConcurrency", xhttpRange},
	"max_connections":     {"maxConnections", xhttpRange},
	"c_max_reuse_times":   {"cMaxReuseTimes", xhttpRange},
	"h_max_request_times": {"hMaxRequestTimes", xhttpRange},
	"h_max_reusable_secs": {"hMaxReusableSecs", xhttpRange},
	"h_keep_alive_period": {"hKeepAlivePeriod", xhttpClientInt},
}

func decodeXHTTPExtraJSON(extra map[string]string) (map[string]interface{}, error) {
	raw := strings.TrimSpace(extra["xhttp_extra"])
	if raw == "" {
		raw = strings.TrimSpace(extra["extra"])
	}
	if raw == "" {
		return nil, nil
	}
	if !strings.HasPrefix(raw, "{") {
		encoded := strings.NewReplacer(" ", "-", "/", "_", "+", "-", "=", "").Replace(raw)
		decoded, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("некорректный base64 JSON: %w", err)
		}
		raw = string(decoded)
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var decoded map[string]interface{}
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("некорректный JSON: %w", err)
	}
	if decoded == nil {
		return nil, fmt.Errorf("ожидался JSON-объект")
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); err == nil {
		return nil, fmt.Errorf("лишние данные после JSON-объекта")
	} else if err.Error() != "EOF" {
		return nil, fmt.Errorf("лишние данные после JSON-объекта: %w", err)
	}
	return decoded, nil
}

// XHTTP mode is a top-level transport field, not a download/base field.
func normalizeXHTTPTopFields(decoded map[string]interface{}) (map[string]interface{}, error) {
	fields := make(map[string]xhttpField, len(xhttpBaseFields)+1)
	for key, field := range xhttpBaseFields {
		fields[key] = field
	}
	fields["mode"] = xhttpField{"mode", xhttpString}
	normalized, err := normalizeXHTTPFields(decoded, fields)
	if err != nil {
		return nil, err
	}
	if raw, ok := normalized["mode"]; ok {
		switch raw {
		case "", "auto", "packet-up", "stream-up", "stream-one":
		default:
			return nil, fmt.Errorf("неподдерживаемый xhttp mode %q", raw)
		}
	}
	return normalized, nil
}

func xhttpExtraOptions(extra map[string]string) (map[string]interface{}, error) {
	decoded, err := decodeXHTTPExtraJSON(extra)
	if err != nil || decoded == nil {
		return nil, err
	}
	if _, exists := decoded["downloadSettings"]; exists {
		return nil, fmt.Errorf("Xray downloadSettings не поддерживается; используйте sing-box download")
	}
	return normalizeXHTTPTopFields(decoded)
}

func normalizeXHTTPFields(decoded map[string]interface{}, fields map[string]xhttpField) (map[string]interface{}, error) {
	normalized := make(map[string]interface{})
	for key := range decoded {
		known := false
		for name, field := range fields {
			if key == name || (field.alias != "" && key == field.alias) {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("неподдерживаемое поле XHTTP %q", key)
		}
	}
	for name, field := range fields {
		if field.alias != "" && field.alias != name {
			if _, a := decoded[name]; a {
				if _, b := decoded[field.alias]; b {
					return nil, fmt.Errorf("XHTTP: одновременно указаны %s и %s", name, field.alias)
				}
			}
		}

		value, exists := decoded[name]
		if !exists && field.alias != "" && field.alias != name {
			value, exists = decoded[field.alias]
		}
		if !exists {
			continue
		}
		switch field.kind {
		case xhttpString:
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("поле %s должно быть строкой", name)
			}
			normalized[name] = text
		case xhttpBool:
			boolean, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("поле %s должно быть bool", name)
			}
			normalized[name] = boolean
		case xhttpClientInt:
			integer, ok := xhttpInt(value)
			if !ok {
				return nil, fmt.Errorf("поле %s должно быть целым числом", name)
			}
			normalized[name] = integer
		case xhttpRange:
			rangeValue, err := normalizeXHTTPRange(value)
			if err != nil {
				return nil, fmt.Errorf("поле %s: %w", name, err)
			}
			normalized[name] = rangeValue
		case xhttpHeaders:
			headerMap, ok := value.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("headers должен быть объектом строк")
			}
			headers := make(map[string]string, len(headerMap))
			for key, rawHeader := range headerMap {
				if strings.EqualFold(key, "host") {
					return nil, fmt.Errorf("headers не может содержать host")
				}
				header, ok := rawHeader.(string)
				if !ok {
					return nil, fmt.Errorf("headers.%s должен быть строкой", key)
				}
				headers[key] = header
			}
			normalized[name] = headers
		case xhttpList:
			switch list := value.(type) {
			case string:
				normalized[name] = list
			case []interface{}:
				for _, item := range list {
					if _, ok := item.(string); !ok {
						return nil, fmt.Errorf("поле %s должно содержать строки", name)
					}
				}
				normalized[name] = list
			default:
				return nil, fmt.Errorf("поле %s должно быть строкой или массивом строк", name)
			}
		case xhttpDownload:
			obj, ok := value.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("download должен быть объектом")
			}
			if _, nested := obj["download"]; nested {
				return nil, fmt.Errorf("вложенный download не поддерживается")
			}
			base := make(map[string]interface{}, len(obj))
			for key, value := range obj {
				if key != "server" && key != "server_port" && key != "detour" && key != "tls" {
					base[key] = value
				}
			}
			download, err := normalizeXHTTPFields(base, xhttpBaseFields)
			if err != nil {
				return nil, fmt.Errorf("download: %w", err)
			}
			for _, key := range []string{"server", "detour"} {
				if v, exists := obj[key]; exists {
					text, ok := v.(string)
					if !ok {
						return nil, fmt.Errorf("download.%s должен быть строкой", key)
					}
					download[key] = text
				}
			}
			if v, exists := obj["server_port"]; exists {
				port, ok := xhttpInt(v)
				if !ok || port < 0 || port > 65535 {
					return nil, fmt.Errorf("download.server_port должен быть числом от 0 до 65535")
				}
				download["server_port"] = port
			}
			if v, exists := obj["tls"]; exists {
				if _, ok := v.(map[string]interface{}); !ok {
					return nil, fmt.Errorf("download.tls должен быть объектом")
				}
				download["tls"] = v
			}
			if _, exists := download["x_padding_bytes"]; !exists {
				download["x_padding_bytes"] = "100-1000"
			}
			normalized[name] = download
		case xhttpXmux:
			xmuxMap, ok := value.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("xmux должен быть объектом")
			}
			xmux, err := normalizeXHTTPFields(xmuxMap, xhttpXmuxFields)
			if err != nil {
				return nil, fmt.Errorf("xmux: %w", err)
			}
			normalized[name] = xmux
		}
	}
	if strategy, exists := normalized["domain_strategy"]; exists {
		switch strategy {
		case "", "as_is", "prefer_ipv4", "prefer_ipv6", "ipv4_only", "ipv6_only":
		default:
			return nil, fmt.Errorf("неизвестный domain_strategy: %v", strategy)
		}
	}
	if padding, exists := normalized["x_padding_bytes"]; exists {
		from, to, _ := parseXHTTPRange(padding)
		if from <= 0 || to <= 0 || to < from {
			return nil, fmt.Errorf("x_padding_bytes должен быть положительным диапазоном")
		}
	}
	if xmux, exists := normalized["xmux"]; exists {
		xmuxMap := xmux.(map[string]interface{})
		_, concurrency, _ := parseXHTTPRange(xmuxMap["max_concurrency"])
		_, connections, _ := parseXHTTPRange(xmuxMap["max_connections"])
		if concurrency > 0 && connections > 0 {
			return nil, fmt.Errorf("xmux.max_connections нельзя указывать вместе с max_concurrency")
		}
	}
	return normalized, nil
}

func validateXHTTPModeOptions(mode string, options map[string]interface{}) error {
	if mode == "" {
		mode = "auto"
	}
	for key, allowed := range map[string][]string{
		"x_padding_placement":   {"", "cookie", "header", "query", "queryInHeader"},
		"x_padding_method":      {"", "repeat-x", "tokenish"},
		"uplink_data_placement": {"", "auto", "body", "cookie", "header"},
		"session_placement":     {"", "path", "cookie", "header", "query"},
		"seq_placement":         {"", "path", "cookie", "header", "query"},
	} {
		if raw, ok := options[key]; ok {
			valid := false
			for _, value := range allowed {
				if raw == value {
					valid = true
					break
				}
			}
			if !valid {
				return fmt.Errorf("неподдерживаемое значение %s: %v", key, raw)
			}
		}
	}
	if placement, _ := options["uplink_data_placement"].(string); (placement == "cookie" || placement == "header") && mode != "packet-up" {
		return fmt.Errorf("uplink_data_placement %s требует packet-up", placement)
	}
	if method, _ := options["uplink_http_method"].(string); strings.EqualFold(method, "GET") && mode != "packet-up" {
		return fmt.Errorf("uplink_http_method GET требует packet-up")
	}
	if limit, ok := options["server_max_header_bytes"].(int64); ok && limit < 0 {
		return fmt.Errorf("server_max_header_bytes не может быть отрицательным")
	}
	if v, ok := options["sc_max_each_post_bytes"]; ok && mode != "stream-one" && mode != "stream-up" {
		from, _, _ := parseXHTTPRange(v)
		if from <= 0 {
			return fmt.Errorf("sc_max_each_post_bytes должен быть положительным")
		}
	}
	return nil
}

func xhttpInt(value interface{}) (int64, bool) {
	switch typed := value.(type) {
	case json.Number:
		integer, err := typed.Int64()
		return integer, err == nil
	case string:
		integer, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return integer, err == nil
	}
	return 0, false
}

func normalizeXHTTPRange(value interface{}) (interface{}, error) {
	from, to, ok := parseXHTTPRange(value)
	if !ok || from < 0 || to < from {
		return nil, fmt.Errorf("ожидалось число или диапазон \"from-to\"")
	}
	if from == to {
		return from, nil
	}
	return fmt.Sprintf("%d-%d", from, to), nil
}

func parseXHTTPRange(value interface{}) (int64, int64, bool) {
	switch typed := value.(type) {
	case json.Number:
		n, err := typed.Int64()
		return n, n, err == nil
	case int64:
		return typed, typed, true
	case string:
		parts := strings.Split(typed, "-")
		if len(parts) > 2 {
			return 0, 0, false
		}
		from, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		if err != nil {
			return 0, 0, false
		}
		to := from
		if len(parts) == 2 {
			to, err = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
			if err != nil {
				return 0, 0, false
			}
		}
		return from, to, true
	case map[string]interface{}:
		from, fromOK := xhttpInt(typed["from"])
		to, toOK := xhttpInt(typed["to"])
		if !fromOK || !toOK {
			return 0, 0, false
		}
		return from, to, true
	}
	return 0, 0, false
}

func xhttpTransportOptions(o *VLESSOptions) (map[string]interface{}, error) {
	transport := make(map[string]interface{})
	// sing-box's parser applies the direct query parameter first and then
	// lets the JSON "extra" object override it.
	if direct := strings.TrimSpace(o.Extra["x_padding_bytes"]); direct != "" {
		value, err := normalizeXHTTPRange(direct)
		if err != nil {
			return nil, err
		}
		transport["x_padding_bytes"] = value
	}
	extra, err := xhttpExtraOptions(o.Extra)
	if err != nil {
		return nil, err
	}
	for key, value := range extra {
		transport[key] = value
	}
	if _, exists := transport["x_padding_bytes"]; !exists {
		transport["x_padding_bytes"] = "100-1000"
	}
	if padding, exists := transport["x_padding_bytes"]; exists {
		from, to, _ := parseXHTTPRange(padding)
		if from <= 0 || to <= 0 || to < from {
			return nil, fmt.Errorf("x_padding_bytes должен быть положительным диапазоном")
		}
	}
	return transport, nil
}

func buildHysteria2Outbound(p Profile) (map[string]interface{}, error) {
	o := p.Hysteria2
	if o == nil {
		return nil, fmt.Errorf("%s: нет параметров Hysteria2", p.Name)
	}
	if o.Server == "" || o.Password == "" {
		return nil, fmt.Errorf("%s: проверьте server и password", p.Name)
	}
	out := map[string]interface{}{
		"type":     "hysteria2",
		"tag":      profileTag(p),
		"server":   o.Server,
		"password": o.Password,
	}
	if o.Ports != "" {
		ports := splitCommaList(o.Ports)
		if len(ports) == 0 {
			return nil, fmt.Errorf("%s: пустой список server ports", p.Name)
		}
		for i, port := range ports {
			p := strings.ReplaceAll(port, ":", "-")
			if err := validatePortOrRange(p); err != nil {
				return nil, err
			}
			if !strings.Contains(p, "-") {
				p += "-" + p
			}
			ports[i] = strings.Replace(p, "-", ":", 1)
		}
		out["server_ports"] = ports
	} else {
		if o.Port < 1 || o.Port > 65535 {
			return nil, fmt.Errorf("%s: некорректный порт", p.Name)
		}
		out["server_port"] = o.Port
	}
	if o.UpMbps < 0 || o.DownMbps < 0 {
		return nil, fmt.Errorf("%s: bandwidth не может быть отрицательным", p.Name)
	}
	switch o.BBRProfile {
	case "", "standard", "conservative", "aggressive":
	default:
		return nil, fmt.Errorf("%s: неизвестный BBR profile %q", p.Name, o.BBRProfile)
	}
	if o.BBRProfile != "" {
		out["bbr_profile"] = o.BBRProfile
	}
	if o.UpMbps > 0 {
		out["up_mbps"] = o.UpMbps
	}
	if o.DownMbps > 0 {
		out["down_mbps"] = o.DownMbps
	}
	if o.Obfs != "" {
		if o.Obfs != "salamander" && o.Obfs != "gecko" {
			return nil, fmt.Errorf("%s: неизвестный тип obfs %q", p.Name, o.Obfs)
		}
		if o.ObfsPass == "" {
			return nil, fmt.Errorf("%s: для obfs необходим password", p.Name)
		}
		obfs := map[string]interface{}{"type": o.Obfs, "password": o.ObfsPass}
		if o.Obfs == "gecko" {
			min, max := o.GeckoMinPacketSize, o.GeckoMaxPacketSize
			if min == 0 {
				min = 512
			}
			if max == 0 {
				max = 1200
			}
			if min < 1 || min > max || max > 2048 {
				return nil, fmt.Errorf("%s: некорректный диапазон Gecko packet size", p.Name)
			}
			if o.GeckoMinPacketSize != 0 {
				obfs["min_packet_size"] = o.GeckoMinPacketSize
			}
			if o.GeckoMaxPacketSize != 0 {
				obfs["max_packet_size"] = o.GeckoMaxPacketSize
			}
		}
		out["obfs"] = obfs
	}
	if o.HopInterval != "" && o.Ports != "" {
		d, err := time.ParseDuration(o.HopInterval)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("%s: hop interval должен быть положительной длительностью, например 30s или 2m", p.Name)
		}
		out["hop_interval"] = o.HopInterval
	}
	if o.HopIntervalMax != "" {
		max, err := time.ParseDuration(o.HopIntervalMax)
		if err != nil || max <= 0 {
			return nil, fmt.Errorf("%s: максимальный hop interval должен быть положительной длительностью, например 2m", p.Name)
		}
		if o.Ports == "" || o.HopInterval == "" {
			return nil, fmt.Errorf("%s: для максимального hop interval укажите порты и минимальный hop interval", p.Name)
		}
		min, err := time.ParseDuration(o.HopInterval)
		if err != nil || min < 5*time.Second || max < min {
			return nil, fmt.Errorf("%s: hop interval должен быть не меньше 5s, а максимальный интервал — не меньше минимального", p.Name)
		}
		out["hop_interval_max"] = o.HopIntervalMax
	}
	for _, field := range []struct{ key, label, value string }{
		{"idle_timeout", "тайм-аут простоя", o.IdleTimeout},
		{"keep_alive_period", "интервал поддержания соединения", o.KeepAlivePeriod},
	} {
		if field.value == "" {
			continue
		}
		d, err := time.ParseDuration(field.value)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("%s: %s должен быть положительной длительностью, например 30s или 2m", p.Name, field.label)
		}
		out[field.key] = field.value
	}
	out["tls"] = tlsOptions(true, o.SNI, o.ALPN, o.Insecure, "")
	return out, nil
}

func buildMieruOutbound(p Profile) (map[string]interface{}, error) {
	o := p.Mieru
	if o == nil {
		return nil, fmt.Errorf("%s: нет параметров Mieru", p.Name)
	}
	if o.Server == "" || o.Username == "" || o.Password == "" {
		return nil, fmt.Errorf("%s: проверьте server, username и password", p.Name)
	}
	if len(o.Bindings) == 0 {
		return nil, fmt.Errorf("%s: нужна хотя бы одна пара port/protocol", p.Name)
	}
	idx := o.ActiveBinding
	if idx < 0 || idx >= len(o.Bindings) {
		idx = 0
	}
	binding := o.Bindings[idx]
	if protocol := strings.ToUpper(binding.Protocol); protocol != "TCP" && protocol != "UDP" {
		return nil, fmt.Errorf("%s: неизвестный транспорт Mieru %q", p.Name, binding.Protocol)
	}
	if err := validatePortOrRange(binding.Port); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Name, err)
	}
	out := map[string]interface{}{
		"type":      "mieru",
		"tag":       profileTag(p),
		"server":    o.Server,
		"transport": strings.ToUpper(binding.Protocol),
		"username":  o.Username,
		"password":  o.Password,
	}
	bindings := []MieruBinding{binding}
	if o.UseAllBindings {
		bindings = nil
		for _, candidate := range o.Bindings {
			if strings.EqualFold(candidate.Protocol, binding.Protocol) {
				bindings = append(bindings, candidate)
			}
		}
	}
	var ranges []string
	for _, b := range bindings {
		if err := validatePortOrRange(b.Port); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		if strings.Contains(b.Port, "-") {
			ranges = append(ranges, b.Port)
			continue
		}
		port, _ := strconv.Atoi(b.Port)
		if _, exists := out["server_port"]; !exists {
			out["server_port"] = port
		} else {
			ranges = append(ranges, fmt.Sprintf("%d-%d", port, port))
		}
	}
	if len(ranges) > 0 {
		out["server_ports"] = ranges
	}
	if o.MTU != 0 && (o.MTU < 1280 || o.MTU > 1400) {
		return nil, fmt.Errorf("%s: Mieru MTU должен быть от 1280 до 1400", p.Name)
	}
	if o.MTU > 0 {
		out["mtu"] = o.MTU
	}
	if o.Multiplexing != "" {
		switch o.Multiplexing {
		case "MULTIPLEXING_DEFAULT", "MULTIPLEXING_OFF", "MULTIPLEXING_LOW", "MULTIPLEXING_MIDDLE", "MULTIPLEXING_HIGH":
		default:
			return nil, fmt.Errorf("%s: неизвестный multiplexing %q", p.Name, o.Multiplexing)
		}
		out["multiplexing"] = o.Multiplexing
	}
	if o.HandshakeMode != "" {
		switch o.HandshakeMode {
		case "HANDSHAKE_DEFAULT", "HANDSHAKE_STANDARD", "HANDSHAKE_NO_WAIT":
		default:
			return nil, fmt.Errorf("%s: неизвестный handshake mode %q", p.Name, o.HandshakeMode)
		}
		out["handshake_mode"] = o.HandshakeMode
	}
	if o.TrafficPattern != "" {
		if err := decodeMieruTrafficPattern(o.TrafficPattern); err != nil {
			return nil, fmt.Errorf("%s: некорректный traffic-pattern: %w", p.Name, err)
		}
		out["traffic_pattern"] = strings.ReplaceAll(o.TrafficPattern, " ", "+")
	}
	return out, nil
}

func buildNaiveOutbound(p Profile) (map[string]interface{}, error) {
	o := p.Naive
	if o == nil {
		return nil, fmt.Errorf("%s: нет параметров NaiveProxy", p.Name)
	}
	if o.Server == "" || o.Port < 1 || o.Port > 65535 {
		return nil, fmt.Errorf("%s: проверьте server и port", p.Name)
	}
	serverName := o.SNI
	if serverName == "" {
		serverName = o.Server
	}
	tls := map[string]interface{}{
		"enabled":     true,
		"server_name": serverName,
	}
	// NaiveProxy uses Chromium's verifier. Unlike Go/uTLS outbounds, it does
	// not consume sing-box's global certificate store, so a private CA must be
	// passed explicitly in tls.certificate/certificate_path.
	if certificate := strings.TrimSpace(o.Certificate); certificate != "" {
		tls["certificate"] = []string{certificate}
	}
	if certificatePath := strings.TrimSpace(o.CertificatePath); certificatePath != "" {
		tls["certificate_path"] = certificatePath
	}
	out := map[string]interface{}{
		"type":        "naive",
		"tag":         profileTag(p),
		"server":      o.Server,
		"server_port": o.Port,
		"tls":         tls,
	}
	if o.Username != "" {
		out["username"] = o.Username
	}
	if o.Password != "" {
		out["password"] = o.Password
	}
	if o.QUIC {
		out["quic"] = true
	}
	if o.UDPOverTCP {
		out["udp_over_tcp"] = map[string]interface{}{"enabled": true, "version": 2}
	}
	if o.InsecureConcurrency < 0 {
		return nil, fmt.Errorf("%s: Insecure Concurrency не может быть отрицательным", p.Name)
	}
	if o.InsecureConcurrency > 0 {
		out["insecure_concurrency"] = o.InsecureConcurrency
	}
	switch o.QUICCongestionControl {
	case "", "bbr", "bbr2", "cubic", "reno":
	default:
		return nil, fmt.Errorf("%s: неизвестный QUIC congestion control", p.Name)
	}
	if o.QUIC && o.QUICCongestionControl != "" {
		out["quic_congestion_control"] = o.QUICCongestionControl
	}
	if len(o.ExtraHeaders) > 0 {
		out["extra_headers"] = o.ExtraHeaders
	}
	if o.Insecure {
		return nil, fmt.Errorf("%s: NaiveProxy в sing-box не поддерживает insecure/skip-cert-verify; используйте сертификат доверенного CA", p.Name)
	}
	if o.Extra["ech"] != "" {
		tls["ech"] = map[string]interface{}{"enabled": true, "config": splitLines(o.Extra["ech"])}
	}
	return out, nil
}

func buildTrustTunnelOutbound(p Profile) (map[string]interface{}, error) {
	o := p.TrustTunnel
	if o == nil {
		return nil, fmt.Errorf("%s: нет параметров TrustTunnel", p.Name)
	}
	if o.Server == "" || o.Port < 1 || o.Port > 65535 || o.Username == "" || o.Password == "" {
		return nil, fmt.Errorf("%s: проверьте server, port, username и password", p.Name)
	}
	out := map[string]interface{}{
		"type":         "trusttunnel",
		"tag":          profileTag(p),
		"server":       o.Server,
		"server_port":  o.Port,
		"username":     o.Username,
		"password":     o.Password,
		"network":      []string{"tcp", "udp"},
		"health_check": true,
	}
	if o.HealthCheck != nil {
		out["health_check"] = *o.HealthCheck
	}
	if o.QUIC {
		out["quic"] = true
	}
	switch o.CongestionController {
	case "", "bbr", "cubic", "reno":
	default:
		return nil, fmt.Errorf("%s: неизвестный congestion controller", p.Name)
	}
	if o.QUIC && o.CongestionController != "" {
		out["congestion_controller"] = o.CongestionController
	}
	if o.CWND < 0 || o.MultiplexMaxConnections < 0 || o.MultiplexMinStreams < 0 || o.MultiplexMaxStreams < 0 {
		return nil, fmt.Errorf("%s: TrustTunnel: параметры CWND и multiplex не могут быть отрицательными", p.Name)
	}
	if o.QUIC && o.CWND > 0 {
		out["cwnd"] = o.CWND
	}
	if o.QUIC && o.DisablePathMTUDiscovery {
		out["disable_path_mtu_discovery"] = true
	}
	if o.MultiplexEnabled {
		out["multiplex"] = map[string]interface{}{"enabled": true, "max_connections": o.MultiplexMaxConnections, "min_streams": o.MultiplexMinStreams, "max_streams": o.MultiplexMaxStreams}
	}

	tls := tlsOptions(true, o.SNI, "", o.Insecure, o.Certificate)
	if o.AntiDPI && o.QUIC {
		return nil, fmt.Errorf("%s: TLS Fragment не применяется к QUIC; отключите Anti-DPI или QUIC", p.Name)
	}
	if o.AntiDPI {
		tls["fragment"] = true
	}
	out["tls"] = tls
	return out, nil
}

func buildOutbound(p Profile) (map[string]interface{}, error) {
	if err := validateProfileInput(p); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Name, err)
	}
	switch p.Type {
	case "trojan":
		return buildTrojanOutbound(p)
	case "anytls":
		return buildAnyTLSOutbound(p)
	case "vless":
		return buildVLESSOutbound(p)
	case "vmess":
		return buildVMessOutbound(p)
	case "tuic":
		return buildTUICOutbound(p)
	case "hysteria2":
		return buildHysteria2Outbound(p)
	case "mieru":
		return buildMieruOutbound(p)
	case "naive":
		return buildNaiveOutbound(p)
	case "trusttunnel":
		return buildTrustTunnelOutbound(p)
	}
	return nil, fmt.Errorf("%s: неизвестный тип %q", p.Name, p.Type)
}

func splitCommaList(s string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	for _, item := range strings.Split(s, "\n") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func buildConfig(settings Settings, profiles []Profile) (map[string]interface{}, error) {
	if err := validatePlatformInbounds(settings); err != nil {
		return nil, err
	}
	if err := validateGroups(settings, profiles); err != nil {
		return nil, err
	}
	inbounds := []interface{}{}
	rules := []interface{}{}
	usedTargets := map[string]bool{"direct": true}
	var outbounds []interface{}

	outbounds = append(outbounds,
		map[string]interface{}{"type": "direct", "tag": "direct"},
	)

	addInbound := func(inbound map[string]interface{}, target string) error {
		tag := inbound["tag"].(string)
		inbounds = append(inbounds, inbound)
		targetTag, err := targetTag(settings, profiles, target)
		if err != nil {
			return err
		}
		if targetTag == "block" {
			rules = append(rules, map[string]interface{}{
				"inbound": []string{tag},
				"action":  "reject",
				"method":  "drop",
			})
			return nil
		}
		usedTargets[targetTag] = true
		rules = append(rules, map[string]interface{}{
			"inbound":  []string{tag},
			"action":   "route",
			"outbound": targetTag,
		})
		return nil
	}

	seenIDs := map[string]bool{}
	seenTun := map[string]bool{}
	type socksAddress struct {
		host string
		port int
	}
	var socksListeners []socksAddress
	autoRouteCount := 0
	for _, inbound := range effectiveInbounds(settings) {
		switch inbound.SniffTimeout {
		case "", "300ms", "500ms", "1s", "2s":
		default:
			return nil, fmt.Errorf("inbound %s: недопустимое время ожидания сниффера", inbound.ID)
		}
		if !inbound.Enabled {
			continue
		}
		id := strings.TrimSpace(inbound.ID)
		if id == "" || seenIDs[id] {
			return nil, fmt.Errorf("inbound: пустой или повторяющийся ID %q", id)
		}
		seenIDs[id] = true
		if inbound.BlockUDP443 && inbound.Type != "tun" {
			return nil, fmt.Errorf("inbound %s: блокировка UDP/443 поддерживается только для TUN", inbound.ID)
		}
		switch inbound.Type {
		case "socks":
			if inbound.Port < 1 || inbound.Port > 65535 {
				return nil, fmt.Errorf("SOCKS5 %s: порт должен быть целым числом от 1 до 65535", id)
			}
			listen := inbound.Listen
			if listen == "" {
				listen = "0.0.0.0"
			}
			if net.ParseIP(listen) == nil {
				return nil, fmt.Errorf("SOCKS5 %s: укажите корректный IP-адрес", id)
			}
			for _, prev := range socksListeners {
				if prev.port == inbound.Port && (prev.host == listen || prev.host == "0.0.0.0" || listen == "0.0.0.0" || prev.host == "::" || listen == "::") {
					return nil, fmt.Errorf("SOCKS5 %s: конфликт адреса или порта %s:%d", id, listen, inbound.Port)
				}
			}
			socksListeners = append(socksListeners, socksAddress{listen, inbound.Port})
			if (inbound.Username == "") != (inbound.Password == "") {
				return nil, fmt.Errorf("SOCKS5 %s: укажите и логин, и пароль", id)
			}
			so := map[string]interface{}{"type": "socks", "tag": id, "listen": listen, "listen_port": inbound.Port}
			if inbound.Username != "" {
				so["users"] = []interface{}{map[string]interface{}{"username": inbound.Username, "password": inbound.Password}}
			}
			if inbound.Sniff {
				sniffRule := map[string]interface{}{"inbound": []string{id}, "action": "sniff"}
				if inbound.SniffTimeout != "" {
					sniffRule["timeout"] = inbound.SniffTimeout
				}
				rules = append(rules, sniffRule)
			}
			if err := addInbound(so, inbound.Target); err != nil {
				return nil, fmt.Errorf("SOCKS5 %s: %w", id, err)
			}
		case "tun":
			name := strings.TrimSpace(inbound.InterfaceName)
			if name == "" {
				return nil, fmt.Errorf("TUN %s: укажите имя интерфейса", id)
			}
			if seenTun[name] {
				return nil, fmt.Errorf("TUN: повторяется интерфейс %s", name)
			}
			seenTun[name] = true
			stack := inbound.Stack
			if stack == "" {
				stack = "gvisor"
			}
			if stack != "gvisor" && stack != "system" && stack != "mixed" {
				return nil, fmt.Errorf("TUN %s: неизвестный стек %s", id, stack)
			}
			address := splitCommaList(inbound.Address)
			if len(address) == 0 {
				return nil, fmt.Errorf("TUN %s: укажите адрес", id)
			}
			for _, prefix := range address {
				if _, _, err := net.ParseCIDR(prefix); err != nil {
					return nil, fmt.Errorf("TUN %s: неверный адрес %s", id, prefix)
				}
			}
			mtu := inbound.MTU
			if mtu == 0 {
				mtu = 1500
			}
			if mtu < 576 || mtu > 9000 {
				return nil, fmt.Errorf("TUN %s: MTU должен быть от 576 до 9000", id)
			}
			if inbound.AutoRedirect && !inbound.AutoRoute {
				return nil, fmt.Errorf("TUN %s: auto_redirect требует auto_route", id)
			}
			if inbound.AutoRoute {
				autoRouteCount++
				if autoRouteCount > 1 {
					return nil, fmt.Errorf("auto_route можно включить только у одного TUN: общие системные правила конфликтуют")
				}
			}
			if (stack == "system" || stack == "mixed") && !isUbuntu() {
				if _, _, err := tunFirewallAddress(inbound); err != nil {
					return nil, fmt.Errorf("TUN %s: firewall требует IPv4 и следующий адрес подсети: %w", id, err)
				}
			}
			tun := map[string]interface{}{"type": "tun", "tag": id, "interface_name": name, "address": address, "mtu": mtu, "auto_route": inbound.AutoRoute, "strict_route": inbound.StrictRoute, "stack": stack}
			if inbound.AutoRedirect {
				tun["auto_redirect"] = true
			}
			// Reject selected TUN UDP/443 before sniff; other inbounds and TCP stay unchanged.
			if inbound.BlockUDP443 {
				rules = append(rules, map[string]interface{}{"inbound": []string{id}, "network": "udp", "port": 443, "action": "reject", "method": "default"})
			}
			sniffRule := map[string]interface{}{"inbound": []string{id}, "action": "sniff"}
			if inbound.SniffTimeout != "" {
				sniffRule["timeout"] = inbound.SniffTimeout
			}
			rules = append(rules, sniffRule)
			if err := addInbound(tun, inbound.Target); err != nil {
				return nil, fmt.Errorf("TUN %s: %w", id, err)
			}
		default:
			return nil, fmt.Errorf("inbound %s: неизвестный тип %q", id, inbound.Type)
		}
	}
	for _, g := range settings.Groups {
		tag := "fallback-" + g.ID
		if !usedTargets[tag] {
			continue
		}
		tags := make([]string, 0, len(g.Profiles))
		for _, id := range g.Profiles {
			p, _ := findProfile(profiles, id)
			pt := profileTag(p)
			tags = append(tags, pt)
			usedTargets[pt] = true
		}
		group := map[string]interface{}{"type": "fallback", "tag": tag, "outbounds": tags}
		if g.Type == "urltest" {
			group["type"] = "urltest"
			if g.URL != "" {
				group["url"] = g.URL
			}
			if g.Interval != "" {
				group["interval"] = g.Interval
			}
			if g.Tolerance != 0 {
				group["tolerance"] = g.Tolerance
			}
			if g.IdleTimeout != "" {
				group["idle_timeout"] = g.IdleTimeout
			}
			if g.InterruptExistConnections {
				group["interrupt_exist_connections"] = true
			}
		} else if g.BlacklistTimeout != "" {
			group["blacklist_timeout"] = g.BlacklistTimeout
		}
		outbounds = append(outbounds, group)
	}
	// Only instantiate outbounds actually referenced by enabled inbounds.
	// Tests use an isolated configuration with their target explicitly bound.
	for _, p := range profiles {
		if !p.Enabled || !usedTargets[profileTag(p)] {
			continue
		}
		out, err := buildOutbound(p)
		if err != nil {
			return nil, err
		}
		outbounds = append(outbounds, out)
	}
	// stable order helps with deterministic checksums and diffs
	sort.SliceStable(outbounds, func(i, j int) bool {
		return fmt.Sprint(outbounds[i].(map[string]interface{})["tag"]) < fmt.Sprint(outbounds[j].(map[string]interface{})["tag"])
	})

	route := map[string]interface{}{
		"rules":                   rules,
		"final":                   "direct",
		"auto_detect_interface":   true,
		"default_domain_resolver": "dns-local",
	}
	dns := map[string]interface{}{
		"servers": []interface{}{
			map[string]interface{}{"type": "local", "tag": "dns-local"},
		},
	}
	config := map[string]interface{}{
		"log": map[string]interface{}{
			"level":     settings.LogLevel,
			"timestamp": true,
		},
		"dns":       dns,
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route":     route,
	}
	if settings.LogLevel == "none" {
		config["log"] = map[string]interface{}{"disabled": true}
	}
	certificateStore := strings.ToLower(strings.TrimSpace(settings.CertificateStore))
	if certificateStore == "" {
		certificateStore = "system"
	}
	switch certificateStore {
	case "system", "mozilla", "chrome", "none":
	default:
		return nil, fmt.Errorf("неизвестное хранилище сертификатов: %s", settings.CertificateStore)
	}
	certificate := strings.TrimSpace(settings.Certificate)
	certificatePath := strings.TrimSpace(settings.CertificatePath)
	if certificateStore != "system" || certificate != "" || certificatePath != "" {
		certificateOptions := map[string]interface{}{}
		if certificateStore != "system" {
			certificateOptions["store"] = certificateStore
		}
		if certificate != "" {
			certificateOptions["certificate"] = []string{certificate}
		}
		if certificatePath != "" {
			certificateOptions["certificate_path"] = []string{certificatePath}
		}
		config["certificate"] = certificateOptions
	}
	if settings.ClashAPIListen != "" {
		secret := settings.ClashAPISecret
		experimental := map[string]interface{}{
			"clash_api": map[string]interface{}{
				"external_controller": settings.ClashAPIListen,
				"secret":              secret,
			},
		}
		config["experimental"] = experimental
	}
	return config, nil
}

func writeConfig(dir string, settings Settings, profiles []Profile) (string, error) {
	config, err := buildConfig(settings, profiles)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "config.json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := atomicWrite(path, append(data, '\n'), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func validateHostPort(host string, port int) error {
	if net.ParseIP(host) == nil && strings.TrimSpace(host) == "" {
		return fmt.Errorf("empty host")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid port")
	}
	return nil
}
