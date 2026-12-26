package main

import (
	"io/fs"
	"strings"
	"testing"
)

func TestHysteria2CongestionGuidance(t *testing.T) {
	for _, tc := range []struct {
		file     string
		required []string
	}{
		{"web/app.js", []string{"Upload и Download влияют на алгоритм в разных направлениях", "пусто или 0 означает BBR независимо от Download", "указанная скорость может включить Brutal", "BBR Profile действует только при BBR", "Default — Standard"}},
		{"web/index.html", []string{"Upload, Download и выбор алгоритма", "Отдельного переключателя BBR / Brutal в этом ядре нет", "Сервер может изменить этот выбор", "Настройки клиента и сервера действуют"}},
	} {
		b, err := fs.ReadFile(webFS, tc.file)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range tc.required {
			if !strings.Contains(string(b), s) {
				t.Errorf("%s: missing %q", tc.file, s)
			}
		}
	}
}
