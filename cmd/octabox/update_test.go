package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestInspectRealReleaseAndMalformed(t *testing.T) {
	path := "/home/user/releases/sbx-keenetic_0.12.0_aarch64-3.10.ipk"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("release not available")
	}
	info, err := inspectIPK(path)
	if err != nil || info.Version != "0.12.0" || info.Architecture != "aarch64-3.10" {
		t.Fatalf("%+v %v", info, err)
	}
	p := filepath.Join(t.TempDir(), "bad.ipk")
	os.WriteFile(p, []byte("not an archive"), 0600)
	if _, err := inspectIPK(p); err == nil {
		t.Fatal("invalid archive accepted")
	}
}
func makeControl(t *testing.T, control string) []byte {
	t.Helper()
	var raw bytes.Buffer
	gz := gzip.NewWriter(&raw)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "./control", Mode: 0644, Size: int64(len(control))}); err != nil {
		t.Fatal(err)
	}
	tw.Write([]byte(control))
	tw.Close()
	gz.Close()
	return raw.Bytes()
}
func TestUpdateRejectsBadControl(t *testing.T) {
	for _, c := range []string{"Package: other\nVersion: 0.12.0\nArchitecture: aarch64-3.10\n", "Package: octabox\nVersion: 0.12.0\nArchitecture: mips\n", "Package: octabox\nVersion: $(evil)\nArchitecture: aarch64-3.10\n", "Package: octabox\nPackage: other\nVersion: 0.12.0\nArchitecture: aarch64-3.10\n"} {
		if _, err := inspectControl(makeControl(t, c)); err == nil {
			t.Fatal("bad control accepted", c)
		}
	}
}
func TestUpdateUploadAndSHA(t *testing.T) {
	path := "/home/user/releases/sbx-keenetic_0.12.0_aarch64-3.10.ipk"
	payload, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("release unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: NewStore("/opt/etc/octabox")}
	dir := t.TempDir()
	req := httptest.NewRequest("POST", "/api/update/upload", bytes.NewReader(payload))
	w := httptest.NewRecorder()
	a.uploadUpdateIn(w, req, dir)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var info updateInfo
	if json.Unmarshal(w.Body.Bytes(), &info) != nil {
		t.Fatal("invalid json")
	}
	h := sha256.Sum256(payload)
	if info.SHA256 != hex.EncodeToString(h[:]) || info.Size != int64(len(payload)) {
		t.Fatalf("bad hash or size %+v", info)
	}
	i, _ := os.Stat(filepath.Join(dir, "pending.ipk"))
	if i.Mode().Perm() != 0600 {
		t.Fatalf("permissions %v", i.Mode())
	}
	req = httptest.NewRequest("POST", "/api/update/upload", strings.NewReader("bad"))
	w = httptest.NewRecorder()
	a.uploadUpdateIn(w, req, dir)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "pending.ipk"))
	if !bytes.Equal(after, payload) {
		t.Fatal("invalid upload overwrote staged file")
	}
}
func TestUpdateCrossOriginBlockedAndAuth(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	for _, tc := range []struct {
		origin string
		want   int
	}{{"http://evil.example", 403}, {"http://example.com", 401}} {
		r := httptest.NewRequest("POST", "http://example.com/api/update/upload", strings.NewReader("x"))
		r.Header.Set("Content-Type", "application/octet-stream")
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("origin %s got %d", tc.origin, w.Code)
		}
	}
}
func TestUpdateLockInheritedByWorker(t *testing.T) {
	dir := t.TempDir()
	lock, err := updateLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", "sleep 2")
	cmd.ExtraFiles = []*os.File{lock}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	lock.Close()
	// The child inherits the lock through ExtraFiles, but process
	// startup time under -race load is not bounded by a fixed sleep:
	// poll until taking the lock actually fails.
	var other *os.File
	waitFor(t, 10*time.Second, "worker retains update lock", func() bool {
		var err error
		other, err = updateLock(dir)
		if err != nil {
			return true
		}
		other.Close()
		other = nil
		return false
	})
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	other, err = updateLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
}
func TestUpdateNeverUsesUserShellArguments(t *testing.T) {
	b, err := os.ReadFile("../../packaging/data/opt/libexec/octabox/install-update")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `opkg install "$PACKAGE"`) {
		t.Fatal("missing fixed opkg invocation")
	}
	_ = http.MethodPost
	_ = syscall.SIGTERM
}

func TestInstallUpdateReauthAndIntegrity(t *testing.T) {
	cfg := t.TempDir()
	dir := t.TempDir()
	password := "test-password-123"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg, "password.hash"), hash, 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{store: NewStore(cfg)}
	a.authData.sessions = map[string]session{"sid": {hash: sha256.Sum256(hash), expires: time.Now().Add(time.Hour)}}
	data := []byte("staged bytes")
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	os.WriteFile(filepath.Join(dir, "pending.ipk"), data, 0600)
	b, _ := json.Marshal(updateInfo{Version: "0.13.0", Architecture: "aarch64-3.10", SHA256: digest, Size: int64(len(data))})
	os.WriteFile(filepath.Join(dir, "pending.json"), b, 0600)
	helper := filepath.Join(dir, "helper")
	os.WriteFile(helper, []byte("#!/bin/sh\nexit 0\n"), 0700)
	launches := 0
	var launchDowngrade bool
	var launchVersion string
	launch := func(_ string, _ *os.File, downgrade bool, target string) error {
		launches++
		launchDowngrade = downgrade
		launchVersion = target
		return nil
	}
	call := func(password, sha string, confirm bool, extras ...bool) int {
		data := map[string]interface{}{"password": password, "sha256": sha, "confirm": confirm}
		if len(extras) > 0 {
			data["allowDowngrade"] = extras[0]
		}
		if len(extras) > 1 {
			data["confirmDowngrade"] = extras[1]
		}
		body, _ := json.Marshal(data)
		req := httptest.NewRequest("POST", "/api/update/install", bytes.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "octabox_session", Value: "sid"})
		w := httptest.NewRecorder()
		a.installUpdateIn(w, req, dir, helper, cfg, launch)
		return w.Code
	}
	if n := call("bad", digest, true); n != 403 {
		t.Fatalf("wrong password %d", n)
	}
	if n := call(password, strings.Repeat("0", 64), true); n != 409 {
		t.Fatalf("wrong hash %d", n)
	}
	if n := call(password, digest, false); n != 400 {
		t.Fatalf("without confirmation %d", n)
	}
	if n := call(password, digest, true, true, false); n != 400 {
		t.Fatalf("downgrade without explicit confirmation %d", n)
	}
	if launches != 0 {
		t.Fatal("invalid request launched")
	}
	os.WriteFile(filepath.Join(dir, "pending.ipk"), []byte("different"), 0600)
	if n := call(password, digest, true); n != 409 {
		t.Fatalf("tampering %d", n)
	}
	os.WriteFile(filepath.Join(dir, "pending.ipk"), data, 0600)
	if n := call(password, digest, true); n != 202 || launches != 1 {
		t.Fatalf("valid update status=%d launched=%d", n, launches)
	}
	if launchDowngrade || launchVersion != "0.13.0" {
		t.Fatal("normal mode or version incorrect")
	}
	if n := call(password, digest, true, true, true); n != 202 || launches != 2 || !launchDowngrade || launchVersion != "0.13.0" {
		t.Fatalf("confirmed downgrade status=%d launched=%d mode=%v version=%s", n, launches, launchDowngrade, launchVersion)
	}
}

func TestUpdateWorkerSimulatedOpkg(t *testing.T) {
	raw, err := os.ReadFile("../../packaging/data/opt/libexec/octabox/install-update")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode, target  string
		compare, install    int
		status, installArgs string
	}{
		{"normal upgrade", "normal", "3.1.8", 1, 0, "succeeded", "install"},
		{"same version", "normal", "3.1.7-~rc.2", 1, 0, "failed", ""},
		{"unconfirmed downgrade", "normal", "3.1.4", 0, 0, "failed", ""},
		{"confirmed downgrade", "downgrade", "3.1.4", 0, 0, "succeeded", "--force-downgrade install"},
		{"comparison error", "normal", "3.1.8", 255, 0, "failed", ""},
		{"install failure", "downgrade", "3.1.4", 0, 1, "failed", "--force-downgrade install"},
		{"invalid mode", "other", "3.1.4", 0, 0, "failed", ""},
		{"invalid version", "downgrade", "3.1.4;bad", 0, 0, "failed", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			opkg := filepath.Join(bin, "opkg")
			versionFile := filepath.Join(dir, "version")
			mock := fmt.Sprintf(`#!/bin/sh
case "$1" in
status) if [ -f %q ]; then v=$(cat %q); else v='3.1.7-~rc.2'; fi; printf 'Package: octabox\nVersion: %%s\nStatus: install ok installed\n' "$v";;
compare-versions) if [ "$3" = '=' ]; then [ "$2" = "$4" ]; exit $?; fi; exit %d;;
*) printf '%%s\n' "$*" > %q; if [ %d -eq 0 ]; then printf '%%s' %q > %q; fi; exit %d;;
esac
`, versionFile, versionFile, tc.compare, filepath.Join(dir, "args"), tc.install, tc.target, versionFile, tc.install)
			if err := os.WriteFile(opkg, []byte(mock), 0700); err != nil {
				t.Fatal(err)
			}
			service := filepath.Join(bin, "service")
			if err := os.WriteFile(service, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
				t.Fatal(err)
			}
			script := strings.ReplaceAll(string(raw), "/opt/var/lib/octabox-update", dir)
			script = strings.ReplaceAll(script, "/opt/etc/init.d/octabox", service)
			script = strings.ReplaceAll(script, "/opt/etc/octabox/.pair-undo.json", filepath.Join(dir, "pair-undo.json"))
			script = strings.Replace(script, "PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin", "PATH="+bin+":/usr/bin:/bin", 1)
			script = strings.Replace(script, "sleep 3", "sleep 0", 1)
			path := filepath.Join(dir, "worker")
			os.WriteFile(path, []byte(script), 0700)
			os.WriteFile(filepath.Join(dir, "pending.ipk"), []byte("mock"), 0600)
			out, err := exec.Command("sh", path, tc.mode, tc.target).CombinedOutput()
			if err != nil {
				t.Fatalf("%v %s", err, out)
			}
			st, _ := os.ReadFile(filepath.Join(dir, "status.json"))
			if !strings.Contains(string(st), tc.status) {
				t.Fatalf("status %s log %s", st, out)
			}
			args, _ := os.ReadFile(filepath.Join(dir, "args"))
			if tc.installArgs == "" {
				if len(args) != 0 {
					t.Fatalf("unexpected install: %s", args)
				}
			} else if string(args) != tc.installArgs+" "+filepath.Join(dir, "pending.ipk")+"\n" {
				t.Fatalf("arguments: %q", args)
			}
			_, err = os.Stat(filepath.Join(dir, "pending.ipk"))
			if (tc.status == "succeeded") != os.IsNotExist(err) {
				t.Fatal("incorrect package cleanup")
			}
		})
	}
}
