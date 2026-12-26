package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func parseNaive(link string) (*Profile, error) {
	trimmed := strings.TrimSpace(link)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http2://") {
		return parseNaiveBase64(trimmed)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "naive+https" && scheme != "naive+quic" {
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("naive: missing server")
	}
	port := 443
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("naive: invalid port")
		}
	}
	username := ""
	password := ""
	if u.User != nil {
		username = u.User.Username()
		password, _ = u.User.Password()
	}
	name := u.Fragment
	if name == "" {
		name = "naive-" + u.Hostname()
	}
	opts := &NaiveOptions{
		Server:       u.Hostname(),
		Port:         port,
		Username:     username,
		Password:     password,
		QUIC:         scheme == "naive+quic",
		SNI:          u.Hostname(),
		ExtraHeaders: map[string]string{},
		Extra:        map[string]string{},
	}
	q, err := strictLinkQuery(u.RawQuery, tlsLinkAliases)
	if err != nil {
		return nil, err
	}
	for key, values := range q {
		value := ""
		if len(values) > 0 {
			value = values[0]
		}
		switch key {
		case "peer", "sni":
			opts.SNI = value
		case "insecure", "allowInsecure", "skip-cert-verify":
			opts.Insecure = value == "1" || strings.EqualFold(value, "true")
		case "certificate", "ca", "ca_cert", "ca-cert":
			opts.Certificate = strings.TrimSpace(value)
		case "certificate_path", "certificate-path", "certificatePath", "ca_path", "ca-path":
			opts.CertificatePath = strings.TrimSpace(value)
		case "extra-headers", "extra_headers":
			parseNaiveExtraHeaders(value, opts.ExtraHeaders)
		default:
			if value != "" {
				opts.Extra[key] = value
			}
		}
	}
	return &Profile{Name: name, Type: "naive", Enabled: true, Link: link, Naive: opts}, nil
}

func parseNaiveBase64(link string) (*Profile, error) {
	rest := link[len("http2://"):]
	encoded := rest
	tail := ""
	if idx := strings.IndexAny(rest, "?#"); idx >= 0 {
		encoded = rest[:idx]
		tail = rest[idx:]
	}
	decoded, err := decodeBase64Lenient(encoded)
	if err != nil {
		return nil, fmt.Errorf("naive http2 base64: %w", err)
	}
	payload := string(decoded)
	at := strings.LastIndex(payload, "@")
	if at < 0 {
		return nil, fmt.Errorf("naive http2 base64: missing userinfo")
	}
	userinfo := payload[:at]
	hostPort := payload[at+1:]
	user := userinfo
	pass := ""
	if idx := strings.Index(userinfo, ":"); idx >= 0 {
		user = userinfo[:idx]
		pass = userinfo[idx+1:]
	}
	u := &url.URL{Scheme: "naive+https", User: url.UserPassword(user, pass)}
	// Reuse the normal parser so the tail (SNI, fragment, etc.) is honoured.
	rebuilt := "naive+https://" + u.User.String() + "@" + hostPort + tail
	return parseNaive(rebuilt)
}

func decodeBase64Lenient(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if data, err := base64.StdEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	if data, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	if data, err := base64.URLEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

func parseNaiveExtraHeaders(value string, dst map[string]string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if strings.HasPrefix(value, "{") {
		var m map[string]string
		if json.Unmarshal([]byte(value), &m) == nil {
			for k, v := range m {
				dst[k] = v
			}
			return
		}
	}
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if idx := strings.Index(line, ":"); idx > 0 {
			dst[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
}

func encodeNaive(p *Profile) (string, error) {
	if p.Naive == nil {
		return "", fmt.Errorf("missing naive options")
	}
	o := p.Naive
	if o.Server == "" {
		return "", fmt.Errorf("naive: server is required")
	}
	scheme := "naive+https"
	if o.QUIC {
		scheme = "naive+quic"
	}
	port := o.Port
	if port == 0 {
		port = 443
	}
	u := &url.URL{Scheme: scheme, Host: joinHostPort(o.Server, port), Fragment: p.Name}
	if o.Username != "" || o.Password != "" {
		u.User = url.UserPassword(o.Username, o.Password)
	}
	q := url.Values{}
	if o.SNI != "" && o.SNI != o.Server {
		q.Set("peer", o.SNI)
	}
	if o.Insecure {
		q.Set("insecure", "1")
	}
	if certificate := strings.TrimSpace(o.Certificate); certificate != "" {
		q.Set("certificate", certificate)
	}
	if certificatePath := strings.TrimSpace(o.CertificatePath); certificatePath != "" {
		q.Set("certificate_path", certificatePath)
	}
	if len(o.ExtraHeaders) > 0 {
		data, _ := json.Marshal(o.ExtraHeaders)
		q.Set("extra-headers", string(data))
	}
	for k, v := range o.Extra {
		if _, exists := q[k]; !exists {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
