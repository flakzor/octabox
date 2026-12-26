package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func parseTUIC(link string) (*Profile, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, fmt.Errorf("TUIC: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "tuic") || u.Hostname() == "" || u.User == nil {
		return nil, fmt.Errorf("TUIC: нужны UUID, password и server")
	}
	password, ok := u.User.Password()
	if !ok || password == "" || u.User.Username() == "" {
		return nil, fmt.Errorf("TUIC v5: нужны UUID и password в ссылке")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("TUIC: неверный port")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("TUIC: путь в ссылке не поддерживается")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("TUIC: неверные параметры ссылки: %w", err)
	}
	aliases := map[string]string{"sni": "sni", "peer": "sni", "alpn": "alpn", "congestion_control": "congestion", "congestion-control": "congestion", "congestion_controller": "congestion", "congestion-controller": "congestion", "udp_relay_mode": "relay", "udp-relay-mode": "relay", "allow_insecure": "insecure", "allowInsecure": "insecure", "insecure": "insecure", "skip-cert-verify": "insecure", "skip_cert_verify": "insecure", "zero_rtt_handshake": "zero", "zero-rtt-handshake": "zero", "zero_rtt": "zero", "heartbeat": "heartbeat", "idle_timeout": "idle", "idle-timeout": "idle"}
	seen := map[string]string{}
	for key, values := range q {
		canonical, exists := aliases[key]
		if !exists {
			return nil, fmt.Errorf("TUIC: неподдерживаемый параметр %q; ссылка не импортирована", key)
		}
		for _, v := range values {
			if prev, ok := seen[canonical]; ok && prev != v {
				return nil, fmt.Errorf("TUIC: противоречивые значения %s", canonical)
			}
			seen[canonical] = v
		}
	}
	o := &TUICOptions{Server: u.Hostname(), Port: port, UUID: u.User.Username(), Password: password, SNI: seen["sni"], ALPN: seen["alpn"], CongestionControl: strings.ToLower(seen["congestion"]), UDPRelayMode: strings.ToLower(seen["relay"]), Heartbeat: seen["heartbeat"], IdleTimeout: seen["idle"]}
	for _, item := range []struct {
		key string
		ptr *bool
	}{{"insecure", &o.Insecure}, {"zero", &o.ZeroRTTHandshake}} {
		if value, ok := seen[item.key]; ok {
			switch strings.ToLower(value) {
			case "1", "true":
				*item.ptr = true
			case "0", "false":
				*item.ptr = false
			default:
				return nil, fmt.Errorf("TUIC: неверное значение %s", item.key)
			}
		}
	}
	name := u.Fragment
	if name == "" {
		name = "tuic-" + o.Server
	}
	p := &Profile{Name: name, Type: "tuic", Enabled: true, Link: link, TUIC: o}
	if err = validateProfileInput(*p); err != nil {
		return nil, err
	}
	if _, err = buildTUICOutbound(*p); err != nil {
		return nil, err
	}
	return p, nil
}
func buildTUICOutbound(p Profile) (map[string]interface{}, error) {
	o := p.TUIC
	if o == nil {
		return nil, fmt.Errorf("TUIC: отсутствуют параметры")
	}
	if err := validateProfileInput(p); err != nil {
		return nil, err
	}
	switch o.CongestionControl {
	case "", "cubic", "new_reno", "bbr":
	default:
		return nil, fmt.Errorf("TUIC: неверный congestion control %q", o.CongestionControl)
	}
	switch o.UDPRelayMode {
	case "", "native", "quic":
	default:
		return nil, fmt.Errorf("TUIC: неверный UDP relay mode %q", o.UDPRelayMode)
	}
	if o.ALPN != "" {
		for _, token := range strings.Split(o.ALPN, ",") {
			token = strings.TrimSpace(token)
			if len(token) == 0 || len(token) > 255 || strings.ContainsAny(token, "\r\n\x00 \t") {
				return nil, fmt.Errorf("TUIC: некорректный ALPN")
			}
		}
	}
	out := map[string]interface{}{"type": "tuic", "tag": profileTag(p), "server": o.Server, "server_port": o.Port, "uuid": o.UUID, "password": o.Password, "tls": tlsOptions(true, o.SNI, o.ALPN, o.Insecure, "")}
	if o.CongestionControl != "" {
		out["congestion_control"] = o.CongestionControl
	}
	if o.UDPRelayMode != "" {
		out["udp_relay_mode"] = o.UDPRelayMode
	}
	if o.ZeroRTTHandshake {
		out["zero_rtt_handshake"] = true
	}
	for _, item := range []struct{ key, value string }{{"heartbeat", o.Heartbeat}, {"idle_timeout", o.IdleTimeout}} {
		if item.value != "" {
			d, err := time.ParseDuration(item.value)
			if err != nil || d <= 0 {
				return nil, fmt.Errorf("TUIC: %s должен быть положительным временем, например 10s", item.key)
			}
			out[item.key] = item.value
		}
	}
	return out, nil
}
func encodeTUIC(p *Profile) (string, error) {
	if p.TUIC == nil {
		return "", fmt.Errorf("TUIC: отсутствуют параметры")
	}
	if _, err := buildTUICOutbound(*p); err != nil {
		return "", err
	}
	o := p.TUIC
	u := &url.URL{Scheme: "tuic", User: url.UserPassword(o.UUID, o.Password), Host: joinHostPort(o.Server, o.Port), Fragment: p.Name}
	q := url.Values{}
	if o.SNI != "" {
		q.Set("sni", o.SNI)
	}
	if o.ALPN != "" {
		q.Set("alpn", o.ALPN)
	}
	if o.CongestionControl != "" {
		q.Set("congestion_control", o.CongestionControl)
	}
	if o.UDPRelayMode != "" {
		q.Set("udp_relay_mode", o.UDPRelayMode)
	}
	if o.Insecure {
		q.Set("allow_insecure", "1")
	}
	if o.ZeroRTTHandshake {
		q.Set("zero_rtt_handshake", "1")
	}
	if o.Heartbeat != "" {
		q.Set("heartbeat", o.Heartbeat)
	}
	if o.IdleTimeout != "" {
		q.Set("idle_timeout", o.IdleTimeout)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
