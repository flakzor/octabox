package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Guards added for 1.0.6: the CSP must not allow data: fonts, the profile
// editor must behave like the other dialogs (inert background, focus return,
// dirty confirmation), closing a dirty inbound/group/subscription editor must
// ask first, keyboard sorting must not leave inner controls in the tab order,
// light-theme colored text must keep AA contrast, and atomicWrite must sync
// the parent directory after rename.
func TestCSPFontSrcSelfOnly(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})).ServeHTTP(rec, req)
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "font-src 'self'") {
		t.Fatalf("CSP missing font-src 'self': %q", csp)
	}
	if strings.Contains(csp, "data:") {
		t.Fatalf("CSP must not allow data: URLs (fonts are served as files): %q", csp)
	}
}

func TestWebModalAndSortGuards106(t *testing.T) {
	index, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	style, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	theme, err := os.ReadFile("web/theme.js")
	if err != nil {
		t.Fatal(err)
	}
	model, err := os.ReadFile("model.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`id="editModal" class="modal hidden" role="dialog" aria-modal="true" aria-labelledby="editTitle"`,
		`id="loginError" class="error" role="alert"`,
		`id="logError" class="error" role="alert"`,
		`aria-label="Пароль"`,
		`<a class="button ghost" href="/api/diagnostics">Скачать диагностику</a>`,
	} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, want := range []string{
		"#8b6127", "#28755a", "#b34e58", "#a74c53", "#6358b8",
		"#8a6323", "#237c64", "#5b6bab", "#24755f",
		"@media(pointer:coarse) and (max-width:700px){.sidebar nav button{min-height:40px}",
	} {
		if !strings.Contains(string(style), want) {
			t.Fatalf("style.css missing %q", want)
		}
	}
	for _, bad := range []string{
		"#c78b38", "#359a76", "#d35c68", "#d6616b", "#7669db",
		"#9d7128", "#2c9b7d", "#7387d8", "#586cc7", "#29866d",
	} {
		if strings.Contains(string(style), bad) {
			t.Fatalf("style.css still uses low-contrast color %q", bad)
		}
	}
	for _, want := range []string{
		"Несохранённый профиль",
		"Несохранённый вход",
		"Несохранённая группа",
		"Несохранённая подписка",
		"subscriptionFormInitial",
		"editAppWasInert",
		"Сортировка клиента",
		`tabindex="-1" class="client-drag"`,
		"dataset.sortTabIndex",
		"!document.hidden&&$('settingsDialog').open",
	} {
		if !strings.Contains(compactGuardSource(string(bundle)), compactGuardSource(want)) {
			t.Fatalf("app.js missing %q", want)
		}
	}
	if !strings.Contains(string(theme), "prefers-color-scheme: dark") {
		t.Fatal("theme.js must honor prefers-color-scheme on first visit")
	}
	for _, want := range []string{"os.Open(filepath.Dir(path))", "dir.Sync()"} {
		if !strings.Contains(string(model), want) {
			t.Fatalf("model.go missing %q (atomicWrite directory sync)", want)
		}
	}
}
