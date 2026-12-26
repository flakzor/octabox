package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateLegacyPathsPreservesCustom(t *testing.T) {
	orig := distribution
	defer func() { distribution = orig }()

	distribution = "keenetic"
	s := DefaultSettings()
	s.CorePath = "/opt/libexec/sbx-keenetic/sing-box-extended"
	s.ConfigDir = "/opt/etc/sbx-keenetic"
	s.LogFile = "/opt/var/log/sbx-keenetic.log"
	s.CorePidFile = "/opt/var/run/sbx-keenetic-core.pid"
	migrateBundledCorePath(&s, true)
	migrateLegacyDefaultPaths(&s)
	if s.CorePath != "/opt/libexec/octabox/sing-box-extended" ||
		s.ConfigDir != "/opt/etc/octabox" ||
		s.LogFile != "/opt/var/log/octabox.log" ||
		s.CorePidFile != "/opt/var/run/octabox-core.pid" {
		t.Fatalf("keenetic legacy paths were not migrated: %+v", s)
	}

	distribution = "ubuntu"
	u := DefaultSettings()
	u.CorePath = "/usr/libexec/sbx-panel/sing-box-extended"
	u.ConfigDir = "/etc/sbx-panel"
	u.LogFile = "/var/log/sbx-panel/sbx-panel.log"
	u.CorePidFile = "/run/sbx-panel/core.pid"
	migrateBundledCorePath(&u, true)
	migrateLegacyDefaultPaths(&u)
	if u.CorePath != "/usr/libexec/octabox/sing-box-extended" ||
		u.ConfigDir != "/etc/octabox" ||
		u.LogFile != "/var/log/octabox/octabox.log" ||
		u.CorePidFile != "/run/octabox/core.pid" {
		t.Fatalf("ubuntu legacy paths were not migrated: %+v", u)
	}

	// Custom user paths must never be overwritten.
	custom := DefaultSettings()
	custom.CorePath = "/opt/custom/sing-box"
	custom.ConfigDir = "/opt/custom/cfg"
	custom.LogFile = "/opt/custom/panel.log"
	custom.CorePidFile = "/opt/custom/core.pid"
	migrateBundledCorePath(&custom, true)
	migrateLegacyDefaultPaths(&custom)
	if custom.CorePath != "/opt/custom/sing-box" ||
		custom.ConfigDir != "/opt/custom/cfg" ||
		custom.LogFile != "/opt/custom/panel.log" ||
		custom.CorePidFile != "/opt/custom/core.pid" {
		t.Fatalf("custom paths were altered: %+v", custom)
	}
}

func TestInstallMigratesFromLegacySbxKeenetic(t *testing.T) {
	pre, err := os.ReadFile("../../packaging/control/preinst")
	if err != nil {
		t.Fatal(err)
	}
	post, err := os.ReadFile("../../packaging/control/postinst")
	if err != nil {
		t.Fatal(err)
	}
	cleanHelper, err := os.ReadFile("../../packaging/data/opt/libexec/octabox/clean-opkg-defaults")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	oldDir := filepath.Join(root, "opt/etc/sbx-keenetic")
	newDir := filepath.Join(root, "opt/etc/octabox")
	initDir := filepath.Join(root, "opt/etc/init.d")
	ndmDir := filepath.Join(root, "opt/etc/ndm/netfilter.d")
	helperDir := filepath.Join(root, "opt/libexec/octabox")
	for _, d := range []string{oldDir, initDir, ndmDir, helperDir, filepath.Join(root, "opt/sbin"), filepath.Join(root, "opt/var/run"), filepath.Join(root, "opt/var/log")} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	legacySettings := `{"autoStart":true,"corePath":"/opt/libexec/sbx-keenetic/sing-box-extended","configDir":"/opt/etc/sbx-keenetic","logFile":"/opt/var/log/sbx-keenetic.log","corePidFile":"/opt/var/run/sbx-keenetic-core.pid","inbounds":[{"id":"socks-in","type":"socks","enabled":true,"listen":"127.0.0.1","port":1080,"target":"direct"}]}` + "\n"
	legacyProfiles := `[{"id":"p1","name":"Berlin","type":"vless"}]` + "\n"
	legacyHash := "v1:salt:hash\n"
	os.WriteFile(filepath.Join(oldDir, "settings.json"), []byte(legacySettings), 0600)
	os.WriteFile(filepath.Join(oldDir, "profiles.json"), []byte(legacyProfiles), 0600)
	os.WriteFile(filepath.Join(oldDir, "password.hash"), []byte(legacyHash), 0600)

	stoppedMarker := filepath.Join(root, "legacy-stopped")
	os.WriteFile(filepath.Join(initDir, "sbx-keenetic"), []byte("#!/bin/sh\n[ \"$1\" = stop ] && : > "+stoppedMarker+"\nexit 0\n"), 0755)
	os.Symlink(filepath.Join(initDir, "sbx-keenetic"), filepath.Join(initDir, "S99sbx-keenetic"))
	os.WriteFile(filepath.Join(ndmDir, "sbx-keenetic-client-nat.sh"), []byte("#!/bin/sh\nexit 0\n"), 0755)
	os.WriteFile(filepath.Join(initDir, "octabox"), []byte("#!/bin/sh\nexit 0\n"), 0755)
	os.WriteFile(filepath.Join(helperDir, "clean-opkg-defaults"), cleanHelper, 0755)

	rewrite := func(src []byte) string {
		return strings.ReplaceAll(string(src), "/opt/", filepath.Join(root, "opt")+"/")
	}
	run := func(name, script string) {
		p := filepath.Join(root, name)
		os.WriteFile(p, []byte(script), 0755)
		out, err := exec.Command("/bin/sh", p).CombinedOutput()
		if err != nil {
			t.Fatalf("%s failed: %v\n%s", name, err, out)
		}
	}

	run("preinst", rewrite(pre))
	run("postinst", rewrite(post))

	// Legacy service was stopped, autostart symlink removed, old netfilter hook removed.
	if _, err := os.Stat(stoppedMarker); err != nil {
		t.Fatalf("legacy sbx-keenetic service was not stopped: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(initDir, "S99sbx-keenetic")); !os.IsNotExist(err) {
		t.Fatalf("legacy S99sbx-keenetic symlink still exists")
	}
	if _, err := os.Stat(filepath.Join(ndmDir, "sbx-keenetic-client-nat.sh")); !os.IsNotExist(err) {
		t.Fatalf("legacy netfilter hook still exists")
	}
	// Legacy config directory is preserved intact as a backup.
	if _, err := os.Stat(filepath.Join(oldDir, "settings.json")); err != nil {
		t.Fatalf("legacy settings backup was removed unexpectedly: %v", err)
	}
	// New Octabox config directory received settings, profiles and password hash without being wiped.
	gotSettings, err := os.ReadFile(filepath.Join(newDir, "settings.json"))
	if err != nil || string(gotSettings) != legacySettings {
		t.Fatalf("migrated settings mismatch: err=%v got=%q", err, gotSettings)
	}
	gotProfiles, err := os.ReadFile(filepath.Join(newDir, "profiles.json"))
	if err != nil || string(gotProfiles) != legacyProfiles {
		t.Fatalf("migrated profiles mismatch: err=%v got=%q", err, gotProfiles)
	}
	gotHash, err := os.ReadFile(filepath.Join(newDir, "password.hash"))
	if err != nil || string(gotHash) != legacyHash {
		t.Fatalf("migrated password.hash mismatch: err=%v got=%q", err, gotHash)
	}
	// Loading the migrated directory via Store auto-rewrites default legacy paths to octabox.
	store := NewStore(newDir)
	if err := store.Load(); err != nil {
		t.Fatalf("Store.Load failed on migrated dir: %v", err)
	}
	if store.Settings.ConfigDir != "/opt/etc/octabox" || store.Settings.LogFile != "/opt/var/log/octabox.log" {
		t.Fatalf("Store.Load did not migrate legacy paths: %+v", store.Settings)
	}
}

func TestEmbeddedOctaboxBrandingAndFavicon(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	h := a.routes()

	req := httptest.NewRequest("GET", "/favicon.svg", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Host = "127.0.0.1:9090"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/favicon.svg status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("/favicon.svg does not look like SVG")
	}

	req2 := httptest.NewRequest("GET", "/", nil)
	req2.RemoteAddr = "127.0.0.1:12345"
	req2.Host = "127.0.0.1:9090"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	body := rec2.Body.String()
	for _, want := range []string{"<title>Octabox</title>", `href="/favicon.svg?v=` + version + `"`, "octaLoginE", "octaSetupE", "octaSideE", "octaTopE"} {
		if !strings.Contains(body, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, bad := range []string{"sbx-keenetic", "sbx-panel"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Fatalf("index.html still contains legacy name %q", bad)
		}
	}
}

func TestInspectRealOctaboxReleasePackages(t *testing.T) {
	dir := os.Getenv("OCTABOX_RELEASE_DIR")
	if dir == "" {
		t.Skip("OCTABOX_RELEASE_DIR not set")
	}
	ipk, err := inspectIPK(filepath.Join(dir, "octabox_"+version+"_aarch64-3.10.ipk"))
	if err != nil {
		t.Fatalf("inspectIPK failed: %v", err)
	}
	if ipk.Version != version || ipk.Architecture != "aarch64-3.10" {
		t.Fatalf("unexpected IPK info: %+v", ipk)
	}
	deb, err := inspectDEB(filepath.Join(dir, "octabox_"+version+"_amd64.deb"))
	if err != nil {
		t.Fatalf("inspectDEB failed: %v", err)
	}
	if deb.Version != version || deb.Architecture != "amd64" {
		t.Fatalf("unexpected DEB info: %+v", deb)
	}
}
