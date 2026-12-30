package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTrafficPatternRoundtrip(t *testing.T) {
	app := &App{}
	input := `{"action":"encode","pattern":{"seed":42,"unlockAll":true,"tcpFragment":{"enable":true,"maxSleepMs":10,"target":"TCP_FRAGMENT_TARGET_FIRST_WRITE","minLen":16,"maxLen":256,"maxFragments":8},"nonce":{"type":"NONCE_TYPE_FIXED","applyToAllUDPPacket":true,"customHexStrings":["00010203","04050607"]},"padding":{"maxEndPaddingLen":100},"lowEntropy":{"mode":"LOW_ENTROPY_MODE_56","maskRotation":"LOW_ENTROPY_MASK_ROTATE_RIGHT_7"}}}`
	w := httptest.NewRecorder()
	app.trafficPattern(w, httptest.NewRequest("POST", "/", bytes.NewBufferString(input)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var encoded struct {
		Encoded string `json:"encoded"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &encoded); err != nil {
		t.Fatal(err)
	}
	if err := decodeMieruTrafficPattern(encoded.Encoded); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]interface{}{"action": "decode", "encoded": encoded.Encoded})
	w = httptest.NewRecorder()
	app.trafficPattern(w, httptest.NewRequest("POST", "/", bytes.NewReader(data)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var got map[string]map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["pattern"]["seed"] != float64(42) {
		t.Fatalf("%v", got)
	}
	var decoded struct {
		Pattern struct {
			Seed        float64 `json:"seed"`
			TcpFragment struct {
				Enable       bool    `json:"enable"`
				MaxSleepMs   float64 `json:"maxSleepMs"`
				Target       string  `json:"target"`
				MinLen       float64 `json:"minLen"`
				MaxLen       float64 `json:"maxLen"`
				MaxFragments float64 `json:"maxFragments"`
			} `json:"tcpFragment"`
		} `json:"pattern"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	tf := decoded.Pattern.TcpFragment
	if !tf.Enable || tf.MaxSleepMs != 10 || tf.Target != "TCP_FRAGMENT_TARGET_FIRST_WRITE" || tf.MinLen != 16 || tf.MaxLen != 256 || tf.MaxFragments != 8 {
		t.Fatalf("tcpFragment roundtrip mismatch: %+v", tf)
	}
}
func TestTrafficPatternInvalidAndUnknown(t *testing.T) {
	for _, input := range []string{`{"action":"encode","pattern":{"tcpFragment":{"maxSleepMs":101}}}, `{"action":"encode","pattern":{"tcpFragment":{"maxFragments":1}}}`, `{"action":"encode","pattern":{"tcpFragment":{"minLen":512,"maxLen":256}}}`, `{"action":"encode","pattern":{"tcpFragment":{"maxLen":1025}}}`, `{"action":"encode","pattern":{"tcpFragment":{"target":"TCP_FRAGMENT_TARGET_UNKNOWN"}}}``, `{"action":"encode","pattern":{"nonce":{"minLen":10,"maxLen":2}}}`, `{"action":"encode","pattern":{"padding":{"maxEndPaddingLen":256}}}`, `{"action":"decode","encoded":"KAE="}`} {
		w := httptest.NewRecorder()
		(&App{}).trafficPattern(w, httptest.NewRequest("POST", "/", bytes.NewBufferString(input)))
		if w.Code == 200 {
			t.Fatalf("accepted %s", input)
		}
	}
	if err := decodeMieruTrafficPattern("YWJj"); err == nil {
		t.Fatal("invalid protobuf accepted")
	}
}

func TestMieruAndHysteriaOptionsCore(t *testing.T) {
	s := DefaultSettings()
	s.Tun.Enabled = false
	profiles := []Profile{
		{ID: "mieru", Name: "mieru", Type: "mieru", Enabled: true, Mieru: &MieruOptions{Server: "127.0.0.1", Username: "user", Password: "pass", Bindings: []MieruBinding{{Port: "2022", Protocol: "TCP"}}, Multiplexing: "MULTIPLEXING_MIDDLE", HandshakeMode: "HANDSHAKE_STANDARD", TrafficPattern: "CCoQARoECAEQCiIYCAMQASoIMDAwMTAyMDMqCDA0MDUwNjA3"}},
		{ID: "hy", Name: "hy", Type: "hysteria2", Enabled: true, Hysteria2: &Hysteria2Options{Server: "127.0.0.1", Port: 443, Password: "secret", Obfs: "gecko", ObfsPass: "test", SNI: "example.com"}},
	}
	cfg, err := buildConfig(s, profiles)
	if err != nil {
		t.Fatal(err)
	}
	if core := os.Getenv("SINGBOX_TEST_CORE"); core != "" {
		data, _ := json.Marshal(cfg)
		file := filepath.Join(t.TempDir(), "config.json")
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(core, "check", "-c", file).CombinedOutput()
		if err != nil {
			t.Fatalf("check: %v: %s", err, output)
		}
	}
	profiles[0].Mieru.Multiplexing = "invalid"
	if _, err := buildOutbound(profiles[0]); err == nil {
		t.Fatal("invalid mux accepted")
	}
	profiles[1].Hysteria2.Obfs = "invalid"
	if _, err := buildOutbound(profiles[1]); err == nil {
		t.Fatal("invalid obfs accepted")
	}
}

func TestTrafficPatternUnknownEnumFailClosed(t *testing.T) {
	w := httptest.NewRecorder()
	(&App{}).trafficPattern(w, httptest.NewRequest("POST", "/", bytes.NewBufferString(`{"action":"encode","pattern":{"nonce":{"type":99}}}`)))
	if w.Code == 200 {
		t.Fatal("unknown nonce type accepted")
	}
}
