package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestEnableInstalledAutostartPreservesFields(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "settings.json")
	original := `{"autoStart":false,"inbounds":[],"future":{"keep":true}}`
	if err := os.WriteFile(p, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := enableInstalledAutostart(d); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var v map[string]json.RawMessage
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if string(v["autoStart"]) != "true" || string(v["future"]) != "{\n    \"keep\": true\n  }" {
		var future map[string]bool
		_ = json.Unmarshal(v["future"], &future)
		if string(v["autoStart"]) != "true" || !future["keep"] {
			t.Fatalf("%s", b)
		}
	}
	if err := os.WriteFile(p, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if enableInstalledAutostart(d) == nil {
		t.Fatal("invalid JSON accepted")
	}
	b, _ = os.ReadFile(p)
	if string(b) != "bad" {
		t.Fatal("invalid file changed")
	}
}
