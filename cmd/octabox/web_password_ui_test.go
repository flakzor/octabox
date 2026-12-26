package main

import (
	"os"
	"strings"
	"testing"
)

// 1.0.7: the password minimum is 8 bytes (backend and frontend hints),
// password fields carry a visibility toggle («глазок»), and the route
// arrow is an SVG icon centered at any font.
func TestPasswordMinLengthAndEye107(t *testing.T) {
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
	for _, want := range []string{"от 8 до 72 байт", "От 8 до 72 байт."} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, bad := range []string{"от 12 до 72", "От 12 до 72"} {
		if strings.Contains(string(index), bad) || strings.Contains(string(bundle), bad) {
			t.Fatalf("stale 12-byte minimum still present: %q", bad)
		}
	}
	for _, want := range []string{
		"password-eye",
		"Показать пароль",
		"Скрыть пароль",
		"decoratePasswordInputs",
		"Пароль должен содержать от 8 до 72 байт.",
		"Новый пароль должен содержать от 8 до 72 байт.",
		"M14 6l6 6-6 6",
	} {
		if !strings.Contains(string(bundle), want) {
			t.Fatalf("app.js missing %q", want)
		}
	}
	for _, want := range []string{
		"#tab-status .route-path .route-arrow{display:inline-flex;align-items:center;justify-content:center;margin-bottom:0;line-height:1}",
		"#tab-status .route-path .route-arrow svg{width:20px;height:20px;flex:none}",
		".password-wrap>input{padding-right:46px}",
		".password-wrap>button.password-eye{position:absolute",
		".password-wrap>button.password-eye:hover{",
	} {
		if !strings.Contains(string(style), want) {
			t.Fatalf("style.css missing %q", want)
		}
	}
	for _, badRule := range []string{
		".route-arrow{margin-bottom:0;line-height:1;transform:translateY(-2px)}",
		".route-arrow{margin-bottom:0;line-height:1;transform:translateY(2px)}",
	} {
		if strings.Contains(string(style), badRule) {
			t.Fatalf("style.css still nudges the route arrow: %q", badRule)
		}
	}
}
