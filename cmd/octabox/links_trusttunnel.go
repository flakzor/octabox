package main

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	ttTagVersion            = 0x00
	ttTagHostname           = 0x01
	ttTagAddress            = 0x02
	ttTagCustomSNI          = 0x03
	ttTagHasIPv6            = 0x04
	ttTagUsername           = 0x05
	ttTagPassword           = 0x06
	ttTagSkipVerification   = 0x07
	ttTagCertificate        = 0x08
	ttTagUpstreamProtocol   = 0x09
	ttTagAntiDPI            = 0x0A
	ttTagClientRandomPrefix = 0x0B
	ttTagName               = 0x0C
	ttTagDNSUpstreams       = 0x0D
	ttTagSubscriptionURL    = 0x0E
	ttTagClientRandomAuth   = 0x0F
	ttTagTLSProfile         = 0x10
	ttCurrentVersion        = 2
)

var ttTLSProfiles = map[byte]string{
	0x00: "chrome",
	0x01: "chrome_canary",
	0x02: "safari",
	0x03: "firefox",
	0x04: "okhttp",
	0x05: "openssl",
	0x06: "boringssl",
}

func ttEncodeVarint(v uint64) ([]byte, error) {
	switch {
	case v <= 0x3f:
		return []byte{byte(v)}, nil
	case v <= 0x3fff:
		return []byte{byte((v >> 8) | 0x40), byte(v)}, nil
	case v <= 0x3fffffff:
		return []byte{byte((v >> 24) | 0x80), byte(v >> 16), byte(v >> 8), byte(v)}, nil
	case v <= 0x3fffffffffffffff:
		return []byte{
			byte((v >> 56) | 0xc0), byte(v >> 48), byte(v >> 40), byte(v >> 32),
			byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v),
		}, nil
	}
	return nil, fmt.Errorf("varint too large")
}

func ttDecodeVarint(data []byte, offset int) (uint64, int, error) {
	if offset >= len(data) {
		return 0, offset, fmt.Errorf("unexpected end of varint")
	}
	first := data[offset]
	switch first >> 6 {
	case 0:
		return uint64(first & 0x3f), offset + 1, nil
	case 1:
		if offset+2 > len(data) {
			return 0, offset, fmt.Errorf("truncated varint")
		}
		return uint64(first&0x3f)<<8 | uint64(data[offset+1]), offset + 2, nil
	case 2:
		if offset+4 > len(data) {
			return 0, offset, fmt.Errorf("truncated varint")
		}
		return uint64(first&0x3f)<<24 | uint64(data[offset+1])<<16 | uint64(data[offset+2])<<8 | uint64(data[offset+3]), offset + 4, nil
	default:
		if offset+8 > len(data) {
			return 0, offset, fmt.Errorf("truncated varint")
		}
		v := uint64(first&0x3f) << 56
		for i := 1; i < 8; i++ {
			v |= uint64(data[offset+i]) << (8 * (7 - i))
		}
		return v, offset + 8, nil
	}
}

func ttTLV(tag uint64, value []byte) ([]byte, error) {
	t, err := ttEncodeVarint(tag)
	if err != nil {
		return nil, err
	}
	l, err := ttEncodeVarint(uint64(len(value)))
	if err != nil {
		return nil, err
	}
	return append(append(t, l...), value...), nil
}

func ttDecodeStringArray(data []byte) ([]string, error) {
	var out []string
	for offset := 0; offset < len(data); {
		l, next, err := ttDecodeVarint(data, offset)
		if err != nil {
			return nil, err
		}
		offset = next
		if uint64(offset)+l > uint64(len(data)) {
			return nil, fmt.Errorf("truncated string array")
		}
		out = append(out, string(data[offset:offset+int(l)]))
		offset += int(l)
	}
	return out, nil
}

func ttEncodeStringArray(items []string) []byte {
	var out []byte
	for _, item := range items {
		l, _ := ttEncodeVarint(uint64(len(item)))
		out = append(out, l...)
		out = append(out, item...)
	}
	return out
}

func derToPEM(der []byte) (string, error) {
	var blocks []string
	for len(der) > 0 {
		if len(der) < 2 || der[0] != 0x30 {
			return "", fmt.Errorf("invalid DER certificate")
		}
		length := int(der[1])
		header := 2
		if length&0x80 != 0 {
			n := length & 0x7f
			if n == 0 || n > 4 || len(der) < 2+n {
				return "", fmt.Errorf("invalid DER length")
			}
			length = 0
			for i := 0; i < n; i++ {
				length = length<<8 | int(der[2+i])
			}
			header = 2 + n
		}
		if length < 0 || header+length > len(der) {
			return "", fmt.Errorf("truncated DER certificate")
		}
		blocks = append(blocks, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der[:header+length]})))
		der = der[header+length:]
	}
	return strings.Join(blocks, ""), nil
}

func pemToDER(certificate string) ([]byte, error) {
	rest := []byte(certificate)
	var out []byte
	for {
		block, remaining := pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type == "CERTIFICATE" {
			out = append(out, block.Bytes...)
		}
		rest = remaining
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no PEM certificate found")
	}
	return out, nil
}

func splitHostPortLoose(value string) (string, int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0, fmt.Errorf("empty address")
	}
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		// A bare IP or hostname means the default port.
		if strings.Count(value, ":") > 1 {
			return "", 0, err
		}
		host = value
		portText = "443"
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port in address %q", value)
	}
	return strings.Trim(host, "[]"), port, nil
}

func parseTrustTunnel(link string) (*Profile, error) {
	trimmed := strings.TrimSpace(link)
	if !strings.HasPrefix(strings.ToLower(trimmed), "tt://") {
		return nil, fmt.Errorf("unsupported scheme")
	}
	encoded := trimmed[len("tt://"):]
	encoded = strings.TrimPrefix(encoded, "?")
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		if payload, err = base64.URLEncoding.DecodeString(encoded); err != nil {
			return nil, fmt.Errorf("tt: invalid base64url: %w", err)
		}
	}
	opts := &TrustTunnelOptions{
		HasIPv6:   true,
		ExtraTags: map[string]string{},
	}
	var hostname, customSNI, name string
	var addresses []string
	var certPEM string
	version := uint64(0)
	for offset := 0; offset < len(payload); {
		tag, next, err := ttDecodeVarint(payload, offset)
		if err != nil {
			return nil, fmt.Errorf("tt: %w", err)
		}
		length, next2, err := ttDecodeVarint(payload, next)
		if err != nil {
			return nil, fmt.Errorf("tt: %w", err)
		}
		offset = next2
		if uint64(offset)+length > uint64(len(payload)) {
			return nil, fmt.Errorf("tt: truncated TLV value")
		}
		value := payload[offset : offset+int(length)]
		offset += int(length)
		switch tag {
		case ttTagVersion:
			v, _, err := ttDecodeVarint(value, 0)
			if err != nil {
				return nil, fmt.Errorf("tt: version: %w", err)
			}
			version = v
		case ttTagHostname:
			hostname = string(value)
		case ttTagAddress:
			addresses = append(addresses, string(value))
		case ttTagCustomSNI:
			customSNI = string(value)
		case ttTagHasIPv6:
			opts.HasIPv6 = len(value) == 1 && value[0] == 1
		case ttTagUsername:
			opts.Username = string(value)
		case ttTagPassword:
			opts.Password = string(value)
		case ttTagSkipVerification:
			opts.Insecure = len(value) == 1 && value[0] == 1
		case ttTagCertificate:
			certPEM, err = derToPEM(value)
			if err != nil {
				return nil, fmt.Errorf("tt: certificate: %w", err)
			}
		case ttTagUpstreamProtocol:
			if len(value) != 1 || (value[0] != 1 && value[0] != 2) {
				return nil, fmt.Errorf("tt: unknown upstream protocol")
			}
			opts.QUIC = value[0] == 2
		case ttTagAntiDPI:
			opts.AntiDPI = len(value) == 1 && value[0] == 1
		case ttTagClientRandomPrefix:
			opts.ClientRandom = string(value)
			opts.IgnoredFields = append(opts.IgnoredFields, "client_random_prefix")
		case ttTagClientRandomAuth:
			opts.ClientRandomKey = string(value)
			opts.IgnoredFields = append(opts.IgnoredFields, "client_random_auth_key")
		case ttTagName:
			name = string(value)
		case ttTagDNSUpstreams:
			opts.DNSUpstreams, err = ttDecodeStringArray(value)
			if err != nil {
				return nil, fmt.Errorf("tt: dns upstreams: %w", err)
			}
			opts.IgnoredFields = append(opts.IgnoredFields, "dns_upstreams")
		case ttTagSubscriptionURL:
			opts.SubscriptionURL = string(value)
		case ttTagTLSProfile:
			if len(value) != 1 {
				return nil, fmt.Errorf("tt: invalid TLS profile")
			}
			profile, ok := ttTLSProfiles[value[0]]
			if !ok {
				return nil, fmt.Errorf("tt: unknown TLS profile %d", value[0])
			}
			opts.TLSProfile = profile
		default:
			opts.ExtraTags[strconv.FormatUint(tag, 10)] = base64.RawURLEncoding.EncodeToString(value)
		}
	}
	if version > ttCurrentVersion {
		return nil, fmt.Errorf("tt: unsupported version %d", version)
	}
	if len(addresses) == 0 {
		if opts.SubscriptionURL != "" {
			return nil, fmt.Errorf("tt: ссылка содержит только subscription_url; вставьте полную ссылку со статическими параметрами")
		}
		return nil, fmt.Errorf("tt: missing server address")
	}
	server, port, err := splitHostPortLoose(addresses[0])
	if err != nil {
		return nil, fmt.Errorf("tt: %w", err)
	}
	opts.Server = server
	opts.Port = port
	opts.Addresses = addresses
	opts.SNI = customSNI
	if opts.SNI == "" {
		opts.SNI = hostname
	}
	if opts.SNI == "" {
		opts.SNI = server
	}
	if hostname == "" {
		hostname = opts.SNI
	}
	opts.Certificate = certPEM
	if name == "" {
		name = "trusttunnel-" + server
	}
	if len(addresses) > 1 {
		opts.IgnoredFields = append(opts.IgnoredFields, "additional addresses are stored but sing-box uses the first one")
	}
	return &Profile{Name: name, Type: "trusttunnel", Enabled: true, Link: link, TrustTunnel: opts}, nil
}

func encodeTrustTunnel(p *Profile) (string, error) {
	if p.TrustTunnel == nil {
		return "", fmt.Errorf("missing trusttunnel options")
	}
	o := p.TrustTunnel
	if o.Server == "" || o.Username == "" || o.Password == "" {
		return "", fmt.Errorf("tt: server, username and password are required")
	}
	var payload []byte
	add := func(tag uint64, value []byte) error {
		entry, err := ttTLV(tag, value)
		if err != nil {
			return err
		}
		payload = append(payload, entry...)
		return nil
	}
	version, _ := ttEncodeVarint(ttCurrentVersion)
	if err := add(ttTagVersion, version); err != nil {
		return "", err
	}
	hostname := o.SNI
	if hostname == "" {
		hostname = o.Server
	}
	if err := add(ttTagHostname, []byte(hostname)); err != nil {
		return "", err
	}
	addresses := o.Addresses
	if len(addresses) == 0 {
		addresses = []string{joinHostPort(o.Server, o.Port)}
	}
	for _, address := range addresses {
		if _, _, err := splitHostPortLoose(address); err != nil {
			return "", fmt.Errorf("tt: bad address %q", address)
		}
		if err := add(ttTagAddress, []byte(address)); err != nil {
			return "", err
		}
	}
	if err := add(ttTagUsername, []byte(o.Username)); err != nil {
		return "", err
	}
	if err := add(ttTagPassword, []byte(o.Password)); err != nil {
		return "", err
	}
	if o.SNI != "" && o.SNI != hostname {
		if err := add(ttTagCustomSNI, []byte(o.SNI)); err != nil {
			return "", err
		}
	}
	if !o.HasIPv6 {
		if err := add(ttTagHasIPv6, []byte{0}); err != nil {
			return "", err
		}
	}
	if o.Insecure {
		if err := add(ttTagSkipVerification, []byte{1}); err != nil {
			return "", err
		}
	}
	if o.Certificate != "" {
		der, err := pemToDER(o.Certificate)
		if err != nil {
			return "", fmt.Errorf("tt: certificate: %w", err)
		}
		if err := add(ttTagCertificate, der); err != nil {
			return "", err
		}
	}
	if o.QUIC {
		if err := add(ttTagUpstreamProtocol, []byte{2}); err != nil {
			return "", err
		}
	}
	if o.AntiDPI {
		if err := add(ttTagAntiDPI, []byte{1}); err != nil {
			return "", err
		}
	}
	if o.ClientRandom != "" {
		if err := add(ttTagClientRandomPrefix, []byte(o.ClientRandom)); err != nil {
			return "", err
		}
	}
	if o.ClientRandomKey != "" {
		if err := add(ttTagClientRandomAuth, []byte(o.ClientRandomKey)); err != nil {
			return "", err
		}
	}
	if o.TLSProfile != "" {
		var code byte
		found := false
		for k, v := range ttTLSProfiles {
			if v == o.TLSProfile {
				code = k
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("tt: unknown TLS profile %q", o.TLSProfile)
		}
		if err := add(ttTagTLSProfile, []byte{code}); err != nil {
			return "", err
		}
	}
	if p.Name != "" {
		if err := add(ttTagName, []byte(p.Name)); err != nil {
			return "", err
		}
	}
	if len(o.DNSUpstreams) > 0 {
		if err := add(ttTagDNSUpstreams, ttEncodeStringArray(o.DNSUpstreams)); err != nil {
			return "", err
		}
	}
	if o.SubscriptionURL != "" {
		if !strings.HasPrefix(o.SubscriptionURL, "https://") {
			return "", fmt.Errorf("tt: subscription URL must be https://")
		}
		if err := add(ttTagSubscriptionURL, []byte(o.SubscriptionURL)); err != nil {
			return "", err
		}
	}
	// Preserve unknown tags for a lossless round-trip.
	for tagText, valueText := range o.ExtraTags {
		tag, err := strconv.ParseUint(tagText, 10, 64)
		if err != nil {
			continue
		}
		value, err := base64.RawURLEncoding.DecodeString(valueText)
		if err != nil {
			continue
		}
		if err := add(tag, value); err != nil {
			return "", err
		}
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return "tt://?" + encoded, nil
}

func parseAnyLink(link string) (*Profile, error) {
	trimmed := strings.TrimSpace(link)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "tuic://"):
		return parseTUIC(trimmed)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojan(trimmed)
	case strings.HasPrefix(lower, "anytls://"):
		return parseAnyTLS(trimmed)
	case strings.HasPrefix(lower, "vmess://"):
		return nil, fmt.Errorf("VMess больше не поддерживается для импорта")
	case strings.HasPrefix(lower, "vless://"):
		return parseVLESS(trimmed)
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return parseHysteria2(trimmed)
	case strings.HasPrefix(lower, "mieru://"), strings.HasPrefix(lower, "mierus://"):
		return parseMieru(trimmed)
	case strings.HasPrefix(lower, "naive+https://"), strings.HasPrefix(lower, "naive+quic://"), strings.HasPrefix(lower, "http2://"):
		return parseNaive(trimmed)
	case strings.HasPrefix(lower, "tt://"):
		return parseTrustTunnel(trimmed)
	}
	return nil, fmt.Errorf("неизвестная схема ссылки (поддерживаются tuic://, trojan://, anytls://, vless://, hysteria2://, mierus://, naive+https://, naive+quic://, tt://)")
}

func encodeProfileLink(p *Profile) (string, error) {
	switch p.Type {
	case "tuic":
		return encodeTUIC(p)
	case "trojan":
		return encodeTrojan(p)
	case "anytls":
		return encodeAnyTLS(p)
	case "vmess":
		return encodeVMess(p)
	case "vless":
		return encodeVLESS(p)
	case "hysteria2":
		return encodeHysteria2(p)
	case "mieru":
		return encodeMieru(p)
	case "naive":
		return encodeNaive(p)
	case "trusttunnel":
		return encodeTrustTunnel(p)
	}
	return "", fmt.Errorf("unknown profile type %q", p.Type)
}

var _ = bytes.MinRead
