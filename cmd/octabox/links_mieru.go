package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func parseMieru(link string) (*Profile, error) {
	trimmed := strings.TrimSpace(link)
	if strings.HasPrefix(strings.ToLower(trimmed), "mieru://") {
		return nil, fmt.Errorf("стандартный mieru:// содержит protobuf и не поддержан; экспортируйте simple-ссылку mierus://")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(u.Scheme, "mierus") {
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}
	if u.User == nil || u.User.Username() == "" {
		return nil, fmt.Errorf("mierus: missing username")
	}
	password, _ := u.User.Password()
	if password == "" {
		return nil, fmt.Errorf("mierus: missing password")
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("mierus: missing server")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("mierus: адрес не должен содержать путь")
	}
	authorityPort := u.Port()
	if authorityPort != "" {
		n, err := strconv.Atoi(authorityPort)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("mierus: некорректный порт после адреса")
		}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("mierus: некорректные параметры: %w", err)
	}
	allowed := map[string]bool{"profile": true, "mtu": true, "multiplexing": true, "handshake-mode": true, "traffic-pattern": true, "port": true, "protocol": true}
	for key, values := range q {
		if !allowed[key] {
			return nil, fmt.Errorf("mierus: неподдерживаемый параметр %q", key)
		}
		if key != "port" && key != "protocol" && len(values) > 1 {
			return nil, fmt.Errorf("mierus: параметр %q указан несколько раз", key)
		}
	}
	opts := &MieruOptions{
		Server:         u.Hostname(),
		Username:       u.User.Username(),
		Password:       password,
		Profile:        q.Get("profile"),
		Multiplexing:   q.Get("multiplexing"),
		HandshakeMode:  q.Get("handshake-mode"),
		TrafficPattern: strings.ReplaceAll(q.Get("traffic-pattern"), " ", "+"),
		Bindings:       []MieruBinding{},
	}
	if opts.Profile == "" {
		opts.Profile = "default"
	}
	if v := q.Get("mtu"); v != "" {
		mtu, err := strconv.Atoi(v)
		if err != nil || mtu < 1280 || mtu > 1400 {
			return nil, fmt.Errorf("mierus: mtu должен быть от 1280 до 1400")
		}
		opts.MTU = mtu
	}
	ports := q["port"]
	protocols := q["protocol"]
	if len(ports) != len(protocols) || len(ports) == 0 {
		return nil, fmt.Errorf("mierus: mismatched or empty port/protocol list")
	}
	for i, port := range ports {
		protocol := strings.ToUpper(protocols[i])
		if protocol != "TCP" && protocol != "UDP" {
			return nil, fmt.Errorf("mierus: invalid protocol %q", protocols[i])
		}
		if err := validatePortOrRange(port); err != nil {
			return nil, fmt.Errorf("mierus: %w", err)
		}
		opts.Bindings = append(opts.Bindings, MieruBinding{Port: port, Protocol: protocol})
	}
	if authorityPort != "" {
		n, _ := strconv.Atoi(authorityPort)
		matched := false
		for _, binding := range opts.Bindings {
			parts := strings.Split(binding.Port, "-")
			lo, _ := strconv.Atoi(parts[0])
			hi := lo
			if len(parts) == 2 {
				hi, _ = strconv.Atoi(parts[1])
			}
			if n >= lo && n <= hi {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("mierus: порт после адреса не совпадает с параметрами port; проверьте ссылку")
		}
	}
	opts.ActiveBinding = 0
	opts.UseAllBindings = true
	name := u.Fragment
	if name == "" {
		name = opts.Profile
		if name == "" || name == "default" {
			name = "mieru-" + opts.Server
		}
	}
	return &Profile{Name: name, Type: "mieru", Enabled: true, Link: link, Mieru: opts}, nil
}

func validatePortOrRange(s string) error {
	parts := strings.Split(s, "-")
	if len(parts) > 2 {
		return fmt.Errorf("invalid port/range %q", s)
	}
	var begin, end int
	var err error
	begin, err = strconv.Atoi(parts[0])
	if err != nil {
		return fmt.Errorf("invalid port %q", s)
	}
	end = begin
	if len(parts) == 2 {
		end, err = strconv.Atoi(parts[1])
		if err != nil {
			return fmt.Errorf("invalid port range %q", s)
		}
	}
	if begin < 1 || begin > 65535 || end < 1 || end > 65535 || begin > end {
		return fmt.Errorf("invalid port/range %q", s)
	}
	return nil
}

// validateMieruBindings validates all pairs, including those not currently active.
func validateMieruBindings(o *MieruOptions) error {
	if o == nil || len(o.Bindings) == 0 {
		return fmt.Errorf("Mieru: нужна хотя бы одна пара транспорт/порт")
	}
	if o.ActiveBinding < 0 || o.ActiveBinding >= len(o.Bindings) {
		return fmt.Errorf("Mieru: выберите активную пару")
	}
	for i, b := range o.Bindings {
		if b.Protocol != "TCP" && b.Protocol != "UDP" {
			return fmt.Errorf("Mieru: пара %d: транспорт должен быть TCP или UDP", i+1)
		}
		if err := validatePortOrRange(b.Port); err != nil {
			return fmt.Errorf("Mieru: пара %d: %w", i+1, err)
		}
	}
	return nil
}

func encodeMieru(p *Profile) (string, error) {
	if p.Mieru == nil {
		return "", fmt.Errorf("missing mieru options")
	}
	o := p.Mieru
	if o.Server == "" || o.Username == "" || o.Password == "" {
		return "", fmt.Errorf("mieru: server, username and password are required")
	}
	if len(o.Bindings) == 0 {
		return "", fmt.Errorf("mieru: at least one port binding is required")
	}
	u := &url.URL{
		Scheme:   "mierus",
		User:     url.UserPassword(o.Username, o.Password),
		Host:     o.Server,
		Fragment: p.Name,
	}
	if strings.Contains(o.Server, ":") {
		u.Host = "[" + strings.Trim(o.Server, "[]") + "]"
	}
	q := url.Values{}
	profile := o.Profile
	if profile == "" {
		profile = "default"
	}
	q.Set("profile", profile)
	if o.MTU > 0 {
		q.Set("mtu", strconv.Itoa(o.MTU))
	}
	if o.Multiplexing != "" {
		q.Set("multiplexing", o.Multiplexing)
	}
	if o.HandshakeMode != "" {
		q.Set("handshake-mode", o.HandshakeMode)
	}
	if o.TrafficPattern != "" {
		q.Set("traffic-pattern", strings.ReplaceAll(o.TrafficPattern, " ", "+"))
	}
	bindings := o.Bindings
	if !o.UseAllBindings && o.ActiveBinding >= 0 && o.ActiveBinding < len(o.Bindings) {
		bindings = []MieruBinding{o.Bindings[o.ActiveBinding]}
	}
	if o.UseAllBindings && o.ActiveBinding >= 0 && o.ActiveBinding < len(o.Bindings) {
		bindings = make([]MieruBinding, 0, len(o.Bindings))
		activeProtocol := o.Bindings[o.ActiveBinding].Protocol
		for _, b := range o.Bindings {
			if b.Protocol == activeProtocol {
				bindings = append(bindings, b)
			}
		}
		for _, b := range o.Bindings {
			if b.Protocol != activeProtocol {
				bindings = append(bindings, b)
			}
		}
	}
	for _, b := range bindings {
		protocol := strings.ToUpper(b.Protocol)
		if protocol == "" {
			protocol = "TCP"
		}
		q.Add("port", b.Port)
		q.Add("protocol", protocol)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
