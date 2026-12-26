package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// VMess version-2 share links contain a Base64-encoded JSON object. Reject
// unrecognised fields rather than silently discarding security parameters.
func parseVMess(link string) (*Profile, error) {
	raw := strings.TrimSpace(link)
	if !strings.HasPrefix(strings.ToLower(raw), "vmess://") {
		return nil, fmt.Errorf("VMess: неверная схема")
	}
	raw = raw[len("vmess://"):]
	var data []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.StdEncoding, base64.RawURLEncoding, base64.URLEncoding} {
		data, err = enc.DecodeString(raw)
		if err == nil {
			break
		}
	}
	if err != nil || len(data) > 65536 {
		return nil, fmt.Errorf("VMess: неверный Base64")
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(data, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("VMess: неверный JSON")
	}
	known := map[string]bool{}
	for _, k := range []string{"v", "ps", "add", "port", "id", "aid", "scy", "net", "type", "host", "path", "tls", "sni", "alpn", "fp", "allowInsecure"} {
		known[k] = true
	}
	for k := range fields {
		if !known[k] {
			return nil, fmt.Errorf("VMess: неподдерживаемый параметр ссылки %s", k)
		}
	}
	get := func(k string) (string, error) {
		b := fields[k]
		if len(b) == 0 {
			return "", nil
		}
		var s string
		if json.Unmarshal(b, &s) == nil {
			return s, nil
		}
		var n json.Number
		if json.Unmarshal(b, &n) == nil {
			return n.String(), nil
		}
		return "", fmt.Errorf("VMess: неверное поле %s", k)
	}
	vals := map[string]string{}
	for k := range fields {
		vals[k], err = get(k)
		if err != nil {
			return nil, err
		}
	}
	if vals["v"] != "" && vals["v"] != "2" {
		return nil, fmt.Errorf("VMess: поддерживается формат ссылки v2")
	}
	if vals["type"] != "" && vals["type"] != "none" {
		return nil, fmt.Errorf("VMess: маскировка type=%s не поддерживается", vals["type"])
	}
	port, e := strconv.Atoi(vals["port"])
	if e != nil {
		return nil, fmt.Errorf("VMess: неверный порт")
	}
	aid := 0
	if vals["aid"] != "" {
		aid, e = strconv.Atoi(vals["aid"])
		if e != nil {
			return nil, fmt.Errorf("VMess: неверный alterId")
		}
	}
	network := vals["net"]
	if network == "" || network == "raw" {
		network = "tcp"
	}
	security := vals["tls"]
	if security == "" {
		security = "none"
	}
	cipher := vals["scy"]
	if cipher == "" {
		cipher = "auto"
	}
	insecure := false
	switch vals["allowInsecure"] {
	case "", "0", "false":
	case "1", "true":
		insecure = true
	default:
		return nil, fmt.Errorf("VMess: неверный allowInsecure")
	}
	v := &VMessOptions{Server: vals["add"], Port: port, UUID: vals["id"], AlterID: aid, Cipher: cipher, Security: security, SNI: vals["sni"], ALPN: vals["alpn"], Fingerprint: vals["fp"], Insecure: insecure, Network: network, Host: vals["host"], Path: vals["path"]}
	if network == "grpc" {
		v.ServiceName = v.Path
		v.Path = ""
	}
	name := vals["ps"]
	if name == "" {
		name = "vmess-" + v.Server
	}
	return &Profile{Name: name, Type: "vmess", Enabled: true, Link: link, VMess: v}, nil
}
func encodeVMess(p *Profile) (string, error) {
	v := p.VMess
	if v == nil {
		return "", fmt.Errorf("VMess: нет параметров")
	}
	if _, err := buildVMessOutbound(*p); err != nil {
		return "", err
	}
	// Export only fields used by the selected transport. Keep the other
	// values in the stored profile so switching back restores them.
	path, host := "", ""
	switch v.Network {
	case "grpc":
		path = v.ServiceName
	case "ws", "httpupgrade":
		path, host = v.Path, v.Host
	}
	tls := v.Security
	if tls == "none" {
		tls = ""
	}
	b, err := json.Marshal(map[string]string{"v": "2", "ps": p.Name, "add": v.Server, "port": strconv.Itoa(v.Port), "id": v.UUID, "aid": strconv.Itoa(v.AlterID), "scy": v.Cipher, "net": v.Network, "type": "none", "host": host, "path": path, "tls": tls, "sni": v.SNI, "alpn": v.ALPN, "fp": v.Fingerprint, "allowInsecure": strconv.FormatBool(v.Insecure)})
	if err != nil {
		return "", err
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(b), nil
}
func buildVMessOutbound(p Profile) (map[string]interface{}, error) {
	v := p.VMess
	if v == nil {
		return nil, fmt.Errorf("VMess: нет параметров")
	}
	switch v.Security {
	case "", "none", "tls":
	default:
		return nil, fmt.Errorf("VMess: поддерживается только TLS или none")
	}
	switch v.Network {
	case "", "tcp", "ws", "grpc", "httpupgrade":
	default:
		return nil, fmt.Errorf("VMess: транспорт %q пока не поддерживается", v.Network)
	}
	switch v.Cipher {
	case "", "auto", "none", "aes-128-gcm", "chacha20-poly1305":
	default:
		return nil, fmt.Errorf("VMess: неподдерживаемое шифрование %q", v.Cipher)
	}
	if v.AlterID < 0 || v.AlterID > 65535 {
		return nil, fmt.Errorf("VMess: неверный alterId")
	}
	tmp := p
	tmp.VLESS = &VLESSOptions{Server: v.Server, Port: v.Port, UUID: v.UUID, Security: v.Security, SNI: v.SNI, ALPN: v.ALPN, Fingerprint: v.Fingerprint, Insecure: v.Insecure, Network: v.Network, Host: v.Host, Path: v.Path, ServiceName: v.ServiceName}
	out, err := buildVLESSOutbound(tmp)
	if err != nil {
		return nil, err
	}
	out["type"] = "vmess"
	cipher := v.Cipher
	if cipher == "" || cipher == "auto" {
		// sing-box auto with TLS selects zero, which Xray rejects.
		cipher = "aes-128-gcm"
	}
	out["security"] = cipher
	out["alter_id"] = v.AlterID
	return out, nil
}
