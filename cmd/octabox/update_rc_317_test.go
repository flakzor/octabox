package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
)

func TestReleaseCandidateControl(t *testing.T) {
	const v = "3.2.0"
	info, err := inspectControl(makeControl(t, "Package: octabox\nVersion: "+v+"\nArchitecture: aarch64-3.10\n"))
	if err != nil || info.Version != v {
		t.Fatalf("control: %+v %v", info, err)
	}
	if p := os.Getenv("SBX_TEST_RELEASE_IPK"); p != "" {
		info, err = inspectIPK(p)
		if err != nil || info.Version != v || info.Architecture != "aarch64-3.10" {
			t.Fatalf("IPK: %+v %v", info, err)
		}
	}
}
func TestEmbeddedWebMatchesFiles(t *testing.T) {
	for _, n := range []string{"web/app.js", "web/style.css", "web/index.html", "web/theme.js"} {
		embedded, err := webFS.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		disk, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(embedded, disk) {
			t.Fatalf("embedded content differs: %s", n)
		}
	}
}

func TestCandidateUpload(t *testing.T) {
	p := os.Getenv("SBX_TEST_RELEASE_IPK")
	if p == "" {
		t.Skip("SBX_TEST_RELEASE_IPK not set")
	}
	payload, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: NewStore(configDirDefault())}
	dir := t.TempDir()
	req := httptest.NewRequest("POST", "/api/update/upload", bytes.NewReader(payload))
	w := httptest.NewRecorder()
	a.uploadUpdateIn(w, req, dir)
	if w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	var info updateInfo
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	if info.Version != "3.2.0" || info.SHA256 != hex.EncodeToString(sum[:]) || info.Size != int64(len(payload)) {
		t.Fatalf("upload: %+v", info)
	}
}
