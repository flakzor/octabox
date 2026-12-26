package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func trojanFromVLESS(v *VLESSOptions) *TrojanOptions {
	return &TrojanOptions{Server: v.Server, Port: v.Port, Password: v.UUID, Security: v.Security, SNI: v.SNI, Fingerprint: v.Fingerprint, PublicKey: v.PublicKey, ShortID: v.ShortID, ALPN: v.ALPN, Insecure: v.Insecure, Network: v.Network, Host: v.Host, Path: v.Path, ServiceName: v.ServiceName, Mode: v.Mode, Extra: v.Extra}
}
func (v *TrojanOptions) asVLESS() *VLESSOptions {
	return &VLESSOptions{Server: v.Server, Port: v.Port, UUID: v.Password, Security: v.Security, SNI: v.SNI, Fingerprint: v.Fingerprint, PublicKey: v.PublicKey, ShortID: v.ShortID, ALPN: v.ALPN, Insecure: v.Insecure, Network: v.Network, Host: v.Host, Path: v.Path, ServiceName: v.ServiceName, Mode: v.Mode, Extra: v.Extra}
}
func parseTrojan(link string) (*Profile, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	if u.Hostname() == "" || u.User == nil || u.User.Username() == "" {
		return nil, fmt.Errorf("trojan: укажите сервер и пароль")
	}
	if _, ok := u.User.Password(); ok {
		return nil, fmt.Errorf("trojan: двоеточие в пароле нужно закодировать как %%3A")
	}
	// Trojan defaults to TLS, unlike VLESS.
	q, err := strictLinkQuery(u.RawQuery, tlsLinkAliases)
	if err != nil {
		return nil, err
	}
	if q.Get("security") == "" {
		q.Set("security", "tls")
	}
	u.RawQuery = q.Encode()
	u.Scheme = "vless"
	p, err := parseVLESS(u.String())
	if err != nil {
		return nil, err
	}
	p.Type = "trojan"
	p.Trojan = trojanFromVLESS(p.VLESS)
	p.VLESS = nil
	p.Link = link
	if u.Fragment == "" {
		p.Name = "trojan-" + u.Hostname()
	}
	return p, nil
}
func encodeTrojan(p *Profile) (string, error) {
	if p.Trojan == nil {
		return "", fmt.Errorf("missing trojan options")
	}
	v := *p
	v.VLESS = p.Trojan.asVLESS()
	s, err := encodeVLESS(&v)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	u.Scheme = "trojan"
	if p.Trojan.Security == "none" {
		q := u.Query()
		q.Set("security", "none")
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}
func buildTrojanOutbound(p Profile) (map[string]interface{}, error) {
	if p.Trojan == nil {
		return nil, fmt.Errorf("%s: нет параметров Trojan", p.Name)
	}
	o := p.Trojan
	if o.Server == "" || o.Port < 1 || o.Port > 65535 || o.Password == "" {
		return nil, fmt.Errorf("%s: проверьте сервер, порт и пароль Trojan", p.Name)
	}
	v := p
	v.VLESS = o.asVLESS()
	out, err := buildVLESSOutbound(v)
	if err != nil {
		return nil, err
	}
	out["type"] = "trojan"
	delete(out, "uuid")
	out["password"] = o.Password
	return out, nil
}

func parseAnyTLS(link string) (*Profile, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	if u.User == nil || u.User.Username() == "" || u.Hostname() == "" {
		return nil, fmt.Errorf("anytls: укажите сервер и пароль")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("anytls: путь в ссылке не поддерживается")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("anytls: неверный порт")
	}
	if _, ok := u.User.Password(); ok {
		return nil, fmt.Errorf("anytls: двоеточие в пароле нужно закодировать как %%3A")
	}
	q, err := strictLinkQuery(u.RawQuery, tlsLinkAliases)
	if err != nil {
		return nil, err
	}
	o := &AnyTLSOptions{Server: u.Hostname(), Port: port, Password: u.User.Username(), Extra: map[string]string{}}
	for k, values := range q {
		v := values[0]
		switch k {
		case "sni", "peer":
			o.SNI = v
		case "fp":
			o.Fingerprint = v
		case "alpn":
			o.ALPN = v
		case "insecure", "allowInsecure", "skip-cert-verify":
			o.Insecure = v == "1" || strings.EqualFold(v, "true")
		case "idle_session_check_interval":
			o.IdleSessionCheckInterval = v
		case "idle_session_timeout":
			o.IdleSessionTimeout = v
		case "min_idle_session":
			o.MinIdleSession, err = strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("anytls: неверный min_idle_session")
			}
		case "client_metadata":
			o.ClientMetadata = v
		default:
			o.Extra[k] = v
		}
	}
	name := u.Fragment
	if name == "" {
		name = "anytls-" + u.Hostname()
	}
	return &Profile{Name: name, Type: "anytls", Enabled: true, Link: link, AnyTLS: o}, nil
}
func encodeAnyTLS(p *Profile) (string, error) {
	o := p.AnyTLS
	if o == nil || o.Server == "" || o.Password == "" || o.Port < 1 || o.Port > 65535 {
		return "", fmt.Errorf("anytls: проверьте сервер, порт и пароль")
	}
	u := &url.URL{Scheme: "anytls", User: url.User(o.Password), Host: joinHostPort(o.Server, o.Port), Fragment: p.Name}
	q := url.Values{}
	for k, v := range o.Extra {
		q.Set(k, v)
	}
	for k, v := range map[string]string{"sni": o.SNI, "fp": o.Fingerprint, "alpn": o.ALPN, "idle_session_check_interval": o.IdleSessionCheckInterval, "idle_session_timeout": o.IdleSessionTimeout, "client_metadata": o.ClientMetadata} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if o.Insecure {
		q.Set("insecure", "1")
	}
	if o.MinIdleSession > 0 {
		q.Set("min_idle_session", strconv.Itoa(o.MinIdleSession))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func buildAnyTLSOutbound(p Profile) (map[string]interface{}, error) {
	o := p.AnyTLS
	if o == nil || o.Server == "" || o.Password == "" || o.Port < 1 || o.Port > 65535 {
		return nil, fmt.Errorf("%s: проверьте сервер, порт и пароль AnyTLS", p.Name)
	}
	if o.MinIdleSession < 0 {
		return nil, fmt.Errorf("%s: min idle session не может быть отрицательным", p.Name)
	}
	out := map[string]interface{}{"type": "anytls", "tag": profileTag(p), "server": o.Server, "server_port": o.Port, "password": o.Password}
	tls := tlsOptions(true, o.SNI, o.ALPN, o.Insecure, "")
	if o.Fingerprint != "" {
		if err := validateFingerprint(o.Fingerprint); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		tls["utls"] = map[string]interface{}{"enabled": true, "fingerprint": o.Fingerprint}
	}
	out["tls"] = tls
	for k, v := range map[string]string{"idle_session_check_interval": o.IdleSessionCheckInterval, "idle_session_timeout": o.IdleSessionTimeout} {
		if v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return nil, fmt.Errorf("%s: некорректный %s", p.Name, k)
			}
			out[k] = v
		}
	}
	if o.MinIdleSession > 0 {
		out["min_idle_session"] = o.MinIdleSession
	}
	if o.ClientMetadata != "" {
		out["client_metadata"] = o.ClientMetadata
	}
	return out, nil
}
