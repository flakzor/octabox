package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func parseVLESS(link string) (*Profile, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(u.Scheme, "vless") {
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}
	if u.User == nil || u.User.Username() == "" {
		return nil, fmt.Errorf("missing uuid")
	}
	if _, ok := u.User.Password(); ok {
		return nil, fmt.Errorf("vless: лишние данные после UUID")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("vless: путь в адресе не поддерживается; используйте параметр path")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid port")
	}
	name := u.Fragment
	if name == "" {
		name = "vless-" + u.Hostname()
	}
	opts := &VLESSOptions{
		Server:   u.Hostname(),
		Port:     port,
		UUID:     u.User.Username(),
		Security: "none",
		Network:  "tcp",
		Extra:    map[string]string{},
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
		case "type":
			if value == "" {
				value = "tcp"
			}
			opts.Network = value
		case "security":
			opts.Security = value
		case "flow":
			opts.Flow = value
		case "sni", "peer":
			opts.SNI = value
		case "fp":
			opts.Fingerprint = value
		case "pbk":
			opts.PublicKey = value
		case "sid":
			opts.ShortID = value
		case "alpn":
			opts.ALPN = value
		case "host":
			opts.Host = value
		case "path":
			opts.Path = value
		case "serviceName":
			opts.ServiceName = value
		case "mode":
			opts.Mode = value
		case "insecure", "skip-cert-verify", "allowInsecure":
			opts.Insecure = value == "1" || strings.EqualFold(value, "true")
		default:
			if value != "" {
				opts.Extra[key] = value
			}
		}
	}
	if opts.Network == "kcp" {
		opts.Network = "mkcp"
	}
	if opts.Network == "mkcp" {
		for _, key := range []string{"path", "host", "serviceName", "mode"} {
			if q.Get(key) != "" {
				return nil, fmt.Errorf("mKCP: параметр ссылки %s не поддерживается; профиль не импортирован", key)
			}
		}
		for _, field := range []struct{ source, target string }{{"mtu", "kcp_mtu"}, {"tti", "kcp_tti"}} {
			if value, ok := opts.Extra[field.source]; ok {
				if other := opts.Extra[field.target]; other != "" && other != value {
					return nil, fmt.Errorf("mKCP: противоречивые значения %s", field.source)
				}
				opts.Extra[field.target] = value
				delete(opts.Extra, field.source)
			}
		}
		if header, ok := opts.Extra["headerType"]; ok {
			if other := opts.Extra["kcp_header_type"]; other != "" && other != header {
				return nil, fmt.Errorf("mKCP: противоречивые значения Header")
			}
			opts.Extra["kcp_header_type"] = header
			delete(opts.Extra, "headerType")
		}
		if seed, ok := opts.Extra["seed"]; ok {
			if other := opts.Extra["kcp_seed"]; other != "" && other != seed {
				return nil, fmt.Errorf("mKCP: противоречивые значения Seed")
			}
			opts.Extra["kcp_seed"] = seed
			delete(opts.Extra, "seed")
		}
	}
	if opts.Network == "xhttp" {
		if raw := opts.Extra["extra"]; raw != "" {
			opts.Extra["xhttp_extra"] = raw
			delete(opts.Extra, "extra")
		}
		if extra, err := decodeXHTTPExtraJSON(opts.Extra); err != nil {
			return nil, fmt.Errorf("vless xhttp extra: %w", err)
		} else if extra != nil {
			normalized, err := normalizeXHTTPTopFields(extra)
			if err != nil {
				return nil, fmt.Errorf("vless xhttp extra: %w", err)
			}
			if raw, ok := normalized["mode"]; ok {
				mode := raw.(string)
				if opts.Mode != "" && mode != "" && opts.Mode != mode {
					return nil, fmt.Errorf("vless xhttp: mode в ссылке и extra различается")
				}
				if opts.Mode == "" {
					opts.Mode = mode
				}
				delete(extra, "mode")
			}
			canonical, err := json.Marshal(extra)
			if err != nil {
				return nil, err
			}
			opts.Extra["xhttp_extra"] = string(canonical)
		}
		if opts.ALPN == "" {
			opts.ALPN = "h2,http/1.1"
		}
	}
	if opts.Security == "" {
		opts.Security = "none"
	}
	if opts.Security == "tls" || opts.Security == "reality" {
		if opts.SNI == "" {
			opts.SNI = opts.Server
		}
	}
	if opts.Network == "ws" && opts.Path == "" {
		opts.Path = "/"
	}
	return &Profile{Name: name, Type: "vless", Enabled: true, Link: link, VLESS: opts}, nil
}

func encodeVLESS(p *Profile) (string, error) {
	if p.VLESS == nil {
		return "", fmt.Errorf("missing vless options")
	}
	o := p.VLESS
	u := &url.URL{Scheme: "vless", User: url.User(o.UUID), Host: joinHostPort(o.Server, o.Port), Fragment: p.Name}
	q := url.Values{}
	if o.Network != "" && o.Network != "tcp" {
		network := o.Network
		if network == "mkcp" {
			network = "kcp"
		}
		q.Set("type", network)
	}
	if o.Security != "" && o.Security != "none" {
		q.Set("security", o.Security)
	}
	if o.Flow != "" {
		q.Set("flow", o.Flow)
	}
	if o.SNI != "" {
		q.Set("sni", o.SNI)
	}
	if o.Fingerprint != "" {
		q.Set("fp", o.Fingerprint)
	}
	if o.PublicKey != "" {
		q.Set("pbk", o.PublicKey)
	}
	if o.ShortID != "" {
		q.Set("sid", o.ShortID)
	}
	if o.ALPN != "" {
		q.Set("alpn", o.ALPN)
	}
	if o.Insecure {
		q.Set("allowInsecure", "1")
	}
	switch o.Network {
	case "ws":
		if o.Host != "" {
			q.Set("host", o.Host)
		}
		if o.Path != "" {
			q.Set("path", o.Path)
		}
	case "grpc":
		if o.ServiceName != "" {
			q.Set("serviceName", o.ServiceName)
		}
	case "http", "h2", "httpupgrade":
		if o.Host != "" {
			q.Set("host", o.Host)
		}
		if o.Path != "" {
			q.Set("path", o.Path)
		}
	case "xhttp":
		if o.Host != "" {
			q.Set("host", o.Host)
		}
		if o.Path != "" {
			q.Set("path", o.Path)
		}
		if o.Mode != "" {
			q.Set("mode", o.Mode)
		}
	}
	if o.Network == "mkcp" || o.Network == "kcp" {
		header := o.Extra["kcp_header_type"]
		if header == "" {
			header = o.Extra["headerType"]
		}
		if header != "" {
			q.Set("headerType", header)
		}
		if seed := o.Extra["kcp_seed"]; seed != "" {
			q.Set("seed", seed)
		}
	}
	for k, v := range o.Extra {
		if k == "kcp_seed" || k == "kcp_header_type" || (strings.HasPrefix(k, "kcp_") && o.Network != "mkcp" && o.Network != "kcp") {
			continue
		}
		if k == "xhttp_extra" || k == "extra" {
			continue
		}
		if _, exists := q[k]; !exists {
			q.Set(k, v)
		}
	}
	if o.Network == "xhttp" {
		extra, err := decodeXHTTPExtraJSON(o.Extra)
		if err != nil {
			return "", fmt.Errorf("vless xhttp extra: %w", err)
		}
		if extra != nil {
			normalized, err := normalizeXHTTPTopFields(extra)
			if err != nil {
				return "", fmt.Errorf("vless xhttp extra: %w", err)
			}
			if rawMode, ok := normalized["mode"]; ok {
				mode := rawMode.(string)
				if o.Mode != "" && mode != "" && o.Mode != mode {
					return "", fmt.Errorf("vless xhttp: mode в профиле и extra различается")
				}
				if o.Mode == "" && mode != "" {
					q.Set("mode", mode)
				}
				delete(extra, "mode")
			}
			raw, err := json.Marshal(extra)
			if err != nil {
				return "", err
			}
			q.Set("extra", base64.RawURLEncoding.EncodeToString(raw))
		}
	} else if raw := strings.TrimSpace(o.Extra["extra"]); raw != "" {
		q.Set("extra", raw)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func joinHostPort(host string, port int) string {
	if strings.Contains(host, ":") {
		return "[" + strings.Trim(host, "[]") + "]:" + strconv.Itoa(port)
	}
	return host + ":" + strconv.Itoa(port)
}

func queryValue(q map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := q[k]; ok {
			switch t := v.(type) {
			case string:
				if t != "" {
					return t
				}
			case json.Number:
				return t.String()
			}
		}
	}
	return ""
}
