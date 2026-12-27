package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsUIFontValidation(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	post := func(font string) *httptest.ResponseRecorder {
		cur, _ := store.Snapshot()
		cur.UIFont = font
		data, _ := json.Marshal(cur)
		w := httptest.NewRecorder()
		a.updateSettings(w, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(data)))
		return w
	}

	allFonts := []string{
		"system", "golos", "inter", "rubik", "roboto",
		"overpass", "onest", "ibm-plex-sans", "manrope",
		"nunito-sans", "fira-sans", "ubuntu", "pt-sans",
	}
	for _, f := range allFonts {
		if w := post(f); w.Code != 200 {
			t.Fatalf("font %q rejected: %d %s", f, w.Code, w.Body.String())
		}
		after, _ := store.Snapshot()
		if after.UIFont != f {
			t.Fatalf("font %q not saved: got %q", f, after.UIFont)
		}
		if !sameEffectiveCore(s, nil, after, nil) {
			t.Fatalf("uiFont %q must not alter effective core config", f)
		}
	}

	if w := post("Comic Sans"); w.Code != 400 || !strings.Contains(w.Body.String(), "шрифт") {
		t.Fatalf("unknown font accepted: %d %s", w.Code, w.Body.String())
	}
	if w := post(""); w.Code != 200 {
		t.Fatalf("empty font rejected: %d %s", w.Code, w.Body.String())
	}
	after, _ := store.Snapshot()
	if after.UIFont != "pt-sans" {
		t.Fatalf("empty font not normalized to default pt-sans: %q", after.UIFont)
	}
	if w := post("  IBM-PLEX-SANS "); w.Code != 200 {
		t.Fatalf("IBM-PLEX-SANS rejected: %d %s", w.Code, w.Body.String())
	}
	after, _ = store.Snapshot()
	if after.UIFont != "ibm-plex-sans" {
		t.Fatalf("case/space not normalized: %q", after.UIFont)
	}
}

func TestRestoreBackupUIFontValidation(t *testing.T) {
	s := testFakeSettings(t, "while :; do sleep 1; done")
	store := NewStore(s.ConfigDir)
	if err := store.UpdateSettings(func(v *Settings) { *v = s }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	restore := func(font string) *httptest.ResponseRecorder {
		cur, profs := store.Snapshot()
		cur.UIFont = font
		payload, _ := json.Marshal(backupData{Version: "3.2.33", Settings: &cur, Profiles: &profs})
		w := httptest.NewRecorder()
		a.restoreBackup(w, httptest.NewRequest("POST", "/api/backup/restore", bytes.NewReader(payload)))
		return w
	}
	if w := restore("Comic Sans"); w.Code != 400 {
		t.Fatalf("invalid font in backup accepted: %d %s", w.Code, w.Body.String())
	}
	if w := restore("Overpass"); w.Code != 200 {
		t.Fatalf("valid font in backup rejected: %d %s", w.Code, w.Body.String())
	}
	after, _ := store.Snapshot()
	if after.UIFont != "overpass" {
		t.Fatalf("backup did not normalize font: %q", after.UIFont)
	}
}
