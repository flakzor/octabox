package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallFreshOrUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name, oldSettings, oldPassword, installed string
		wantAuto                                  bool
		wantInbounds                              int
	}{
		{"fresh", "", "", "{}\n", true, 0},
		{"upgrade-explicit", `{"autoStart":false,"inbounds":[{"id":"old","type":"socks","enabled":false}]}`, "hash", "", false, 1},
		{"upgrade-empty-legacy", "{}\n", "hash", "", false, 2},
		{"retained-password", "", "hash", "{}\n", false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "opt/etc/octabox")
			initdir := filepath.Join(root, "opt/etc/init.d")
			os.MkdirAll(dir, 0755)
			os.MkdirAll(initdir, 0755)
			os.MkdirAll(filepath.Join(root, "opt/sbin"), 0755)
			exe, _ := os.Executable()
			os.WriteFile(filepath.Join(root, "opt/sbin/octabox"), []byte("#!/bin/sh\nSBX_INSTALL_HELPER=1 exec "+exe+" -test.run=TestInstallHelper -- \"$@\"\n"), 0755)
			os.WriteFile(filepath.Join(initdir, "octabox"), []byte("#!/bin/sh\nexit 0\n"), 0755)
			if tc.oldSettings != "" {
				os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.oldSettings), 0600)
			}
			if tc.oldPassword != "" {
				os.WriteFile(filepath.Join(dir, "password.hash"), []byte(tc.oldPassword), 0600)
			}
			run := func(name string) {
				raw, e := os.ReadFile(filepath.Join("../../packaging/control", name))
				if e != nil {
					t.Fatal(e)
				}
				script := strings.ReplaceAll(string(raw), "/opt/", root+"/opt/")
				path := filepath.Join(root, name)
				os.WriteFile(path, []byte(script), 0755)
				c := exec.Command("sh", path, "configure")
				c.Env = append(os.Environ(), "IPKG_INSTROOT=")
				if out, e := c.CombinedOutput(); e != nil {
					t.Fatalf("%s %v %s", name, e, out)
				}
			}
			run("preinst")
			if tc.oldSettings == "" {
				os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.installed), 0600)
			}
			run("postinst")
			store := NewStore(dir)
			if e := store.Load(); e != nil {
				t.Fatal(e)
			}
			settings, _ := store.Snapshot()
			if settings.AutoStart != tc.wantAuto || len(effectiveInbounds(settings)) != tc.wantInbounds {
				t.Fatalf("settings=%+v inbounds=%+v", settings, effectiveInbounds(settings))
			}
			if tc.oldSettings != "" {
				data, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
				var before, after map[string]json.RawMessage
				if json.Unmarshal([]byte(tc.oldSettings), &before) != nil || json.Unmarshal(data, &after) != nil {
					t.Fatal("bad JSON")
				}
				b1, _ := json.Marshal(before)
				b2, _ := json.Marshal(after)
				if string(b1) != string(b2) {
					t.Fatalf("other settings changed: %s", data)
				}
			}
			if tc.oldPassword != "" {
				data, _ := os.ReadFile(filepath.Join(dir, "password.hash"))
				if string(data) != tc.oldPassword {
					t.Fatal("password changed")
				}
			}
		})
	}
}

func TestInstallHelper(t *testing.T) {
	if os.Getenv("SBX_INSTALL_HELPER") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "-config-dir" && i+1 < len(os.Args) {
			if err := enableInstalledAutostart(os.Args[i+1]); err != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(1)
}
