package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestUninstallAuthorizationAndConfirmation(t *testing.T) {
	dir := t.TempDir()
	a := &App{store: NewStore(dir)}
	hash, _ := bcrypt.GenerateFromPassword([]byte("password-123456"), bcrypt.MinCost)
	os.WriteFile(a.passwordFile(), hash, 0600)
	req := httptest.NewRequest("POST", "http://router:9090/api/login", strings.NewReader(`{"password":"password-123456"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.login(w, req)
	cookie := w.Result().Cookies()[0]
	count := 0
	launch := func() error { count++; return nil }
	h := a.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.performUninstall(w, r, dir, launch) }))
	call := func(c *http.Cookie, confirm, pw, origin, ct string) int {
		data, _ := json.Marshal(map[string]string{"confirm": confirm, "password": pw})
		r := httptest.NewRequest("POST", "http://router:9090/api/uninstall", bytes.NewReader(data))
		r.Header.Set("Content-Type", ct)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, v := range []struct {
		c                       *http.Cookie
		confirm, pw, origin, ct string
		want                    int
	}{{nil, "УДАЛИТЬ", "password-123456", "", "application/json", 401}, {cookie, "yes", "password-123456", "", "application/json", 400}, {cookie, "УДАЛИТЬ", "password-123456", "http://evil", "application/json", 403}, {cookie, "УДАЛИТЬ", "password-123456", "", "text/plain", 415}, {cookie, "УДАЛИТЬ", "incorrect-password", "", "application/json", 403}} {
		if c := call(v.c, v.confirm, v.pw, v.origin, v.ct); c != v.want {
			t.Fatal(c, v.want)
		}
	}
	uninstallMu.Lock()
	uninstallStarted = false
	uninstallMu.Unlock()
	defer func() { uninstallMu.Lock(); uninstallStarted = false; uninstallMu.Unlock() }()
	if c := call(cookie, "УДАЛИТЬ", "password-123456", "http://router:9090", "application/json"); c != 202 {
		t.Fatal(c)
	}
	if count != 1 {
		t.Fatal(count)
	}
	if c := call(cookie, "УДАЛИТЬ", "password-123456", "", "application/json"); c != 409 {
		t.Fatal(c)
	}
	if count != 1 {
		t.Fatal(count)
	}
}
func TestUninstallLaunchFailureAndNonstandardDir(t *testing.T) {
	dir := t.TempDir()
	a := &App{store: NewStore(dir)}
	data, _ := json.Marshal(map[string]string{"confirm": "УДАЛИТЬ", "password": "fake-password-123"})
	r := httptest.NewRequest("POST", "http://router:9090/api/uninstall", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.requestUninstall(w, r)
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	h, _ := bcrypt.GenerateFromPassword([]byte("fake-password-123"), bcrypt.MinCost)
	os.WriteFile(a.passwordFile(), h, 0600)
	login := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"fake-password-123"}`))
	login.Header.Set("Content-Type", "application/json")
	lw := httptest.NewRecorder()
	a.login(lw, login)
	r = httptest.NewRequest("POST", "http://router:9090/api/uninstall", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(lw.Result().Cookies()[0])
	w = httptest.NewRecorder()
	a.performUninstall(w, r, dir, func() error { return errors.New("missing") })
	if w.Code != 500 {
		t.Fatal(w.Code, w.Body)
	}
}
func TestUninstallHelperIsolated(t *testing.T) {
	source, e := os.ReadFile("../../packaging/data/opt/libexec/octabox/uninstall-self")
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"ok", "remove-fails", "list-fails", "still-installed"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			opt := filepath.Join(root, "opt")
			for _, d := range []string{"etc/octabox", "var/log", "var/run", "libexec/octabox", "share/octabox", "etc/init.d", "bin"} {
				os.MkdirAll(filepath.Join(opt, d), 0700)
			}
			for _, p := range []string{"etc/octabox/profiles.json", "etc/octabox/password.hash", "var/log/octabox.log", "var/log/octabox.log.1", "var/log/octabox.log.9", "var/run/octabox.pid", "var/run/octabox-core.pid", "etc/other-application", "share/octabox/foreign-data"} {
				os.WriteFile(filepath.Join(opt, p), []byte("safe"), 0600)
			}
			os.Symlink("/unrelated/daemon", filepath.Join(opt, "etc/init.d/S99octabox"))
			mock := "#!/bin/sh\ncase \"$1\" in remove) [ \"$MOCK_MODE\" != remove-fails ] || exit 1; rm -f \"$MOCK_HELPER\";; list-installed) [ \"$MOCK_MODE\" != list-fails ] || exit 1; [ \"$MOCK_MODE\" != still-installed ] || echo 'octabox - 0.2.0'; exit 0;; *) exit 1;; esac\n"
			os.WriteFile(filepath.Join(opt, "bin/opkg"), []byte(mock), 0700)
			script := strings.ReplaceAll(string(source), "/opt", opt)
			script = strings.Replace(script, "sleep 3", ":", 1)
			path := filepath.Join(opt, "libexec/octabox/uninstall-self")
			os.WriteFile(path, []byte(script), 0700)
			cmd := exec.Command("/bin/sh", path)
			cmd.Env = append(os.Environ(), "MOCK_MODE="+mode, "MOCK_HELPER="+path)
			err := cmd.Run()
			if (err == nil) != (mode == "ok") {
				t.Fatal(mode, err)
			}
			_, profileErr := os.Stat(filepath.Join(opt, "etc/octabox/profiles.json"))
			_, logErr := os.Stat(filepath.Join(opt, "var/log/octabox.log.1"))
			_, failErr := os.Stat(filepath.Join(opt, "var/log/octabox-uninstall-error.log"))
			if mode == "ok" {
				if _, err := os.Stat(filepath.Join(opt, "var/log/octabox.log.9")); !os.IsNotExist(err) {
					t.Fatal("archive 9 survived", err)
				}
				if !os.IsNotExist(profileErr) || !os.IsNotExist(logErr) || !os.IsNotExist(failErr) {
					t.Fatal(profileErr, logErr, failErr)
				}
			} else {
				if profileErr != nil || failErr != nil {
					t.Fatal(profileErr, failErr)
				}
			}
			if _, e := os.Stat(filepath.Join(opt, "etc/other-application")); e != nil {
				t.Fatal("foreign removed", e)
			}
			if _, e := os.Stat(filepath.Join(opt, "share/octabox/foreign-data")); e != nil {
				t.Fatal("foreign removed", e)
			}
			link, e := os.Readlink(filepath.Join(opt, "etc/init.d/S99octabox"))
			if e != nil || link != "/unrelated/daemon" {
				t.Fatal(link, e)
			}
		})
	}
}

func TestPrermOnlyRemovesOwnedLinks(t *testing.T) {
	data, err := os.ReadFile("../../packaging/control/prerm")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"owned", "unrelated", "missing"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			opt := filepath.Join(root, "opt")
			init := filepath.Join(opt, "etc/init.d")
			os.MkdirAll(init, 0700)
			marker := filepath.Join(root, "stopped")
			daemon := filepath.Join(init, "octabox")
			os.WriteFile(daemon, []byte("#!/bin/sh\necho stop > '"+marker+"'\n"), 0700)
			link := filepath.Join(init, "S99octabox")
			if mode == "owned" {
				os.Symlink(daemon, link)
			} else if mode == "unrelated" {
				os.Symlink("/other/service", link)
			}
			path := filepath.Join(root, "prerm")
			os.WriteFile(path, []byte(strings.ReplaceAll(string(data), "/opt", opt)), 0700)
			cmd := exec.Command("/bin/sh", path, "remove")
			cmd.Env = append(os.Environ(), "IPKG_INSTROOT=")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if _, err := os.Stat(marker); err != nil {
				t.Fatal("service stop not requested", err)
			}
			_, err := os.Lstat(link)
			if mode == "owned" && !os.IsNotExist(err) {
				t.Fatal("owned link retained")
			}
			if mode == "unrelated" && err != nil {
				t.Fatal("unrelated link deleted")
			}
		})
	}
}
