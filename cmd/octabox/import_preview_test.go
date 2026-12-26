package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestImportPreviewDoesNotSave(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	a := &App{store: s}
	body := map[string]interface{}{"link": "mierus://user:pass@example.com:20100?port=20100-20120&protocol=UDP", "preview": true}
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	a.importLink(w, httptest.NewRequest("POST", "/api/import", bytes.NewReader(b)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var result struct {
		Imported []Profile `json:"imported"`
		Errors   []string  `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Imported) != 1 || len(result.Errors) != 0 {
		t.Fatalf("%s %v", w.Body.String(), err)
	}
	_, ps := s.Snapshot()
	if len(ps) != 0 {
		t.Fatal("preview saved profile")
	}
}
