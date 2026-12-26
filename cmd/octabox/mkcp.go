package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// This core implements the classic mKCP wire format. It interoperates with
// Xray mkcp-legacy without a header was tested. Other upstream header types
// require a matching server and have not been independently interoperability tested.
func mkcpOptions(network, security, flow string, extra map[string]string) (map[string]interface{}, error) {
	if network != "mkcp" && network != "kcp" {
		return nil, nil
	}
	if security == "reality" {
		return nil, fmt.Errorf("mKCP несовместим с REALITY; выберите TLS или None")
	}
	if flow != "" {
		return nil, fmt.Errorf("mKCP несовместим с VLESS Flow; выберите None")
	}
	if err := validateEmptyLegacyMask(extra); err != nil {
		return nil, err
	}
	header := strings.TrimSpace(extra["kcp_header_type"])
	linkHeader := strings.TrimSpace(extra["headerType"])
	if header != "" && linkHeader != "" && header != linkHeader {
		return nil, fmt.Errorf("mKCP: противоречивые значения Header")
	}
	if header == "" {
		header = linkHeader
	}
	switch header {
	case "", "none", "srtp", "utp", "wechat-video", "dtls", "wireguard":
	default:
		return nil, fmt.Errorf("mKCP: неизвестный Header %q", header)
	}
	if extra["seed"] != "" && extra["kcp_seed"] != "" && extra["seed"] != extra["kcp_seed"] {
		return nil, fmt.Errorf("mKCP: seed указан с разными значениями")
	}
	opts := map[string]interface{}{"type": "mkcp"}
	if header != "" && header != "none" {
		opts["header_type"] = header
	}
	seed := extra["kcp_seed"]
	if seed == "" {
		seed = extra["seed"]
	}
	if len(seed) > 256 || strings.ContainsAny(seed, "\r\n\x00") {
		return nil, fmt.Errorf("mKCP: некорректный Seed")
	}
	if seed != "" {
		opts["seed"] = seed
	}
	fields := []struct {
		key, field string
		min, max   uint64
	}{
		{"kcp_mtu", "mtu", 576, 1460}, {"kcp_tti", "tti", 10, 100},
		{"kcp_uplink", "uplink_capacity", 1, 1000}, {"kcp_downlink", "downlink_capacity", 1, 1000},
		{"kcp_read_buffer", "read_buffer_size", 1, 32}, {"kcp_write_buffer", "write_buffer_size", 1, 32},
	}
	for _, f := range fields {
		raw := strings.TrimSpace(extra[f.key])
		if raw == "" {
			continue
		}
		n, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || n < f.min || n > f.max {
			return nil, fmt.Errorf("mKCP %s: укажите целое число %d–%d или оставьте пустым", f.field, f.min, f.max)
		}
		opts[f.field] = n
	}
	switch strings.ToLower(extra["kcp_congestion"]) {
	case "", "false":
	case "true":
		opts["congestion"] = true
	default:
		return nil, fmt.Errorf("mKCP congestion: ожидается true или false")
	}
	return opts, nil
}

// Accept only one unambiguous empty mkcp-legacy UDP mask. It corresponds to
// the existing headerless, seedless legacy transport; all other masks fail closed.
func validateEmptyLegacyMask(extra map[string]string) error {
	raw := ""
	for _, key := range []string{"fm", "finalmask", "finalMask"} {
		value := strings.TrimSpace(extra[key])
		if value == "" {
			continue
		}
		if raw != "" {
			return fmt.Errorf("mKCP: FinalMask указан несколько раз")
		}
		raw = value
	}
	if raw == "" {
		return nil
	}
	// Check duplicate keys before struct decoding, which otherwise accepts them.
	check := json.NewDecoder(strings.NewReader(raw))
	if err := rejectDuplicateJSONKeys(check); err != nil {
		return fmt.Errorf("mKCP FinalMask: %w", err)
	}
	if _, err := check.Token(); err != io.EOF {
		return fmt.Errorf("mKCP: некорректный FinalMask")
	}
	unsupported := fmt.Errorf("mKCP: поддерживается только пустой mkcp-legacy FinalMask")
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &root); err != nil || len(root) != 1 || root["udp"] == nil {
		return unsupported
	}
	var udp []map[string]json.RawMessage
	if err := json.Unmarshal(root["udp"], &udp); err != nil || len(udp) != 1 || len(udp[0]) != 2 || udp[0]["type"] == nil || udp[0]["settings"] == nil {
		return unsupported
	}
	var kind string
	if err := json.Unmarshal(udp[0]["type"], &kind); err != nil || kind != "mkcp-legacy" {
		return unsupported
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(udp[0]["settings"], &settings); err != nil || settings == nil {
		return unsupported
	}
	for key, value := range settings {
		if key != "header" && key != "value" {
			return unsupported
		}
		if string(value) == "null" {
			return unsupported
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil || text != "" {
			return unsupported
		}
	}
	if extra["kcp_header_type"] != "" && extra["kcp_header_type"] != "none" || extra["headerType"] != "" && extra["headerType"] != "none" || extra["seed"] != "" || extra["kcp_seed"] != "" {
		return fmt.Errorf("mKCP: пустой mkcp-legacy несовместим с заданными Header или Seed")
	}
	return nil
}
func rejectDuplicateJSONKeys(d *json.Decoder) error {
	tok, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			k, ok := key.(string)
			if !ok || seen[k] {
				return fmt.Errorf("повторное поле JSON")
			}
			seen[k] = true
			if err = rejectDuplicateJSONKeys(d); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	case '[':
		for d.More() {
			if err = rejectDuplicateJSONKeys(d); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	default:
		return fmt.Errorf("некорректный JSON")
	}
}
