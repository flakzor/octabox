package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Multi-port authority is valid in Hysteria URIs but rejected by net/url.
func hysteria2URI(link string) (*url.URL, string, error) {
	link = strings.TrimSpace(link)
	sep := strings.Index(link, "://")
	if sep < 0 {
		return nil, "", fmt.Errorf("некорректная ссылка Hysteria2")
	}
	scheme := strings.ToLower(link[:sep])
	if scheme != "hy2" && scheme != "hysteria2" {
		return nil, "", fmt.Errorf("unsupported scheme: %s", scheme)
	}
	rest := link[sep+3:]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	authority := rest[:end]
	hostStart := strings.LastIndex(authority, "@") + 1
	hostport := authority[hostStart:]
	host, portSpec := hostport, ""
	if strings.HasPrefix(hostport, "[") {
		n := strings.Index(hostport, "]")
		if n < 0 {
			return nil, "", fmt.Errorf("некорректный IPv6 адрес")
		}
		host = hostport[:n+1]
		tail := hostport[n+1:]
		if tail != "" {
			if !strings.HasPrefix(tail, ":") {
				return nil, "", fmt.Errorf("invalid port")
			}
			portSpec = tail[1:]
			if portSpec == "" {
				return nil, "", fmt.Errorf("empty port")
			}
		}
	} else if n := strings.LastIndex(hostport, ":"); n >= 0 {
		host = hostport[:n]
		portSpec = hostport[n+1:]
		if portSpec == "" {
			return nil, "", fmt.Errorf("empty port")
		}
	}
	if host == "" {
		return nil, "", fmt.Errorf("missing server")
	}
	multi := strings.ContainsAny(portSpec, ",-")
	if multi {
		for _, part := range strings.Split(portSpec, ",") {
			if err := validatePortOrRange(part); err != nil {
				return nil, "", err
			}
		}
		authority = authority[:hostStart] + host + ":443"
	}
	u, err := url.Parse(scheme + "://" + authority + rest[end:])
	if err != nil {
		return nil, "", err
	}
	if u.Hostname() == "" {
		return nil, "", fmt.Errorf("missing server")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, "", fmt.Errorf("неподдерживаемый путь в ссылке Hysteria2")
	}
	return u, func() string {
		if multi {
			return portSpec
		}
		return ""
	}(), nil
}

func parseHysteria2(link string) (*Profile, error) {
	u, authorityPorts, err := hysteria2URI(link)
	if err != nil {
		return nil, err
	}
	port := 443
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid port")
		}
	}
	password := ""
	if u.User != nil {
		password = u.User.Username()
		if p, ok := u.User.Password(); ok {
			password += ":" + p
		}
	}
	if password == "" {
		return nil, fmt.Errorf("missing hysteria2 auth")
	}
	name := u.Fragment
	if name == "" {
		name = "hysteria2-" + u.Hostname()
	}
	opts := &Hysteria2Options{Server: u.Hostname(), Port: port, Ports: authorityPorts, Password: password, SNI: u.Hostname()}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("некорректные параметры ссылки: %w", err)
	}
	aliases := map[string]string{"security": "security", "sni": "sni", "peer": "sni", "insecure": "insecure", "skip-cert-verify": "insecure", "allowInsecure": "insecure", "obfs": "obfs", "obfs-password": "obfs-password", "up": "up", "upmbps": "up", "up_mbps": "up", "down": "down", "downmbps": "down", "down_mbps": "down", "alpn": "alpn", "ports": "ports", "server_ports": "ports", "mport": "ports", "hop_interval": "hop_interval", "hop-interval": "hop_interval", "fp": "fingerprint", "fingerprint": "fingerprint", "minPacketSize": "min_packet_size", "maxPacketSize": "max_packet_size", "min_packet_size": "min_packet_size", "max_packet_size": "max_packet_size"}
	seen := map[string]string{}
	for key, values := range q {
		canon, ok := aliases[key]
		if !ok {
			return nil, fmt.Errorf("неподдерживаемый параметр Hysteria2 %q; ссылка не импортирована", key)
		}
		for _, v := range values {
			if prev, exists := seen[canon]; exists && prev != v {
				return nil, fmt.Errorf("противоречивые значения параметра %s", canon)
			}
			seen[canon] = v
		}
	}
	for key, value := range seen {
		switch key {
		case "fingerprint":
			opts.Fingerprint = value
		case "min_packet_size", "max_packet_size":
			n, e := strconv.Atoi(value)
			if e != nil || n < 1 || n > 2048 {
				return nil, fmt.Errorf("некорректный размер пакета Gecko %q", key)
			}
			if key == "min_packet_size" {
				opts.GeckoMinPacketSize = n
			} else {
				opts.GeckoMaxPacketSize = n
			}
		case "security":
			// Hysteria2 always uses TLS; this common URI extension only
			// restates that property. Never accept a request to disable it.
			if !strings.EqualFold(value, "tls") {
				return nil, fmt.Errorf("Hysteria2 использует только TLS: недопустимое security %q", value)
			}
		case "sni":
			opts.SNI = value
		case "insecure":
			switch strings.ToLower(value) {
			case "1", "true":
				opts.Insecure = true
			case "0", "false":
				opts.Insecure = false
			default:
				return nil, fmt.Errorf("некорректный insecure %q", value)
			}
		case "obfs":
			opts.Obfs = value
		case "obfs-password":
			opts.ObfsPass = value
		case "up", "down":
			v, e := strconv.Atoi(value)
			if e != nil || v < 0 {
				return nil, fmt.Errorf("некорректный %s Mbps", key)
			}
			if key == "up" {
				opts.UpMbps = v
			} else {
				opts.DownMbps = v
			}
		case "alpn":
			opts.ALPN = value
		case "ports":
			if authorityPorts != "" && authorityPorts != value {
				return nil, fmt.Errorf("противоречивые порты в адресе и параметрах")
			}
			opts.Ports = value
		case "hop_interval":
			opts.HopInterval = value
		}
	}
	if (opts.GeckoMinPacketSize != 0 || opts.GeckoMaxPacketSize != 0) && opts.Obfs != "gecko" {
		return nil, fmt.Errorf("размеры пакетов применимы только к obfs=gecko")
	}
	if opts.GeckoMinPacketSize != 0 && opts.GeckoMaxPacketSize != 0 && opts.GeckoMinPacketSize > opts.GeckoMaxPacketSize {
		return nil, fmt.Errorf("минимальный размер Gecko больше максимального")
	}
	if opts.Ports != "" {
		ports := splitCommaList(opts.Ports)
		if len(ports) == 0 {
			return nil, fmt.Errorf("empty server ports")
		}
		for _, p := range ports {
			if err := validatePortOrRange(strings.ReplaceAll(p, ":", "-")); err != nil {
				return nil, err
			}
		}
	}
	return &Profile{Name: name, Type: "hysteria2", Enabled: true, Link: link, Hysteria2: opts}, nil
}

func encodeHysteria2(p *Profile) (string, error) {
	if p.Hysteria2 == nil {
		return "", fmt.Errorf("missing hysteria2 options")
	}
	o := p.Hysteria2
	u := &url.URL{
		Scheme:   "hysteria2",
		User:     url.User(o.Password),
		Host:     joinHostPort(o.Server, o.Port),
		Fragment: p.Name,
	}
	q := url.Values{}
	if o.Fingerprint != "" {
		q.Set("fp", o.Fingerprint)
	}
	if o.Obfs == "gecko" && o.GeckoMinPacketSize > 0 {
		q.Set("minPacketSize", strconv.Itoa(o.GeckoMinPacketSize))
	}
	if o.Obfs == "gecko" && o.GeckoMaxPacketSize > 0 {
		q.Set("maxPacketSize", strconv.Itoa(o.GeckoMaxPacketSize))
	}
	if o.SNI != "" && o.SNI != o.Server {
		q.Set("sni", o.SNI)
	}
	if o.Insecure {
		q.Set("insecure", "1")
	}
	if o.Obfs != "" {
		q.Set("obfs", o.Obfs)
	}
	if o.ObfsPass != "" {
		q.Set("obfs-password", o.ObfsPass)
	}
	if o.UpMbps > 0 {
		q.Set("upmbps", strconv.Itoa(o.UpMbps))
	}
	if o.DownMbps > 0 {
		q.Set("downmbps", strconv.Itoa(o.DownMbps))
	}
	if o.ALPN != "" {
		q.Set("alpn", o.ALPN)
	}
	if o.Ports != "" {
		q.Set("mport", o.Ports)
	}
	if o.HopInterval != "" {
		q.Set("hop_interval", o.HopInterval)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
