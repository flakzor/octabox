package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const uninstallHelper = "/opt/libexec/octabox/uninstall-self"

var uninstallMu sync.Mutex
var uninstallStarted bool

// Do not expose a shell, arbitrary paths or opkg arguments to the caller.
func (a *App) requestUninstall(w http.ResponseWriter, r *http.Request) {
	if isUbuntu() {
		writeError(w, 400, "удаление Ubuntu-пакета выполняется через apt")
		return
	}
	a.performUninstall(w, r, "/opt/etc/octabox", launchUninstall)
}
func (a *App) performUninstall(w http.ResponseWriter, r *http.Request, allowedDir string, launch func() error) {
	if !requireSameOriginJSON(w, r) {
		return
	}
	var body struct {
		Confirm  string `json:"confirm"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &body); err != nil || len(body.Password) > 72 {
		writeError(w, 400, "некорректный запрос")
		return
	}
	if body.Confirm != "УДАЛИТЬ" {
		writeError(w, 400, "для подтверждения введите УДАЛИТЬ")
		return
	}
	// This helper cleans only the standard Entware paths. Refuse a custom data
	// directory rather than accidentally deleting a different installation.
	if filepath.Clean(a.store.dir) != filepath.Clean(allowedDir) {
		writeError(w, 400, "автоматическое удаление доступно только для стандартной установки Entware")
		return
	}
	ip := clientIP(r)
	// Snapshot and session check under the mutex; bcrypt runs unlocked, the
	// final section re-validates under both locks before launching removal.
	a.authData.mu.Lock()
	if a.ipBlockedLocked(ip) {
		a.authData.mu.Unlock()
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := a.currentHash()
	if err != nil {
		a.authData.mu.Unlock()
		writeError(w, 500, "не удалось проверить пароль")
		return
	}
	cookie, err := r.Cookie("octabox_session")
	if err != nil {
		a.authData.mu.Unlock()
		writeError(w, 401, "войдите с паролем")
		return
	}
	sess, ok := a.authData.sessions[cookie.Value]
	if !ok || time.Now().After(sess.expires) || sess.hash != sha256.Sum256(hash) {
		a.authData.mu.Unlock()
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	a.authData.mu.Unlock()
	if !acquireBcrypt() {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, []byte(body.Password))
	releaseBcrypt()
	if compareErr != nil {
		a.authData.mu.Lock()
		a.recordFailureLocked(ip)
		a.authData.mu.Unlock()
		writeError(w, 403, "неверный пароль")
		return
	}
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	unlock, err := passwordFileLock(a.store.dir)
	if err != nil {
		writeError(w, 500, "не удалось проверить пароль")
		return
	}
	defer unlock()
	cookie, err = r.Cookie("octabox_session")
	if err != nil {
		writeError(w, 401, "войдите с паролем")
		return
	}
	sess, ok = a.authData.sessions[cookie.Value]
	if now, herr := a.currentHash(); herr != nil || string(now) != string(hash) || !ok || time.Now().After(sess.expires) || sess.hash != sha256.Sum256(hash) {
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	a.clearAttemptsLocked(ip)
	uninstallMu.Lock()
	defer uninstallMu.Unlock()
	if uninstallStarted {
		writeError(w, 409, "удаление уже запущено")
		return
	}
	if err := launch(); err != nil {
		writeError(w, 500, "не удалось запустить удаление: "+err.Error())
		return
	}
	uninstallStarted = true
	writeJSON(w, 202, map[string]interface{}{"started": true, "message": "Удаление запущено, результат ещё не подтверждён."})
}
func launchUninstall() error {
	// Serialize package removal with an upload/install worker across restarts.
	lock, err := updateLock(updateDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	st, err := os.Stat(uninstallHelper)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("помощник удаления отсутствует")
	}
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer null.Close()
	cmd := exec.Command("/bin/sh", uninstallHelper)
	cmd.Env = []string{"PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Stdin = null
	cmd.Stdout = null
	cmd.Stderr = null
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{lock}
	if err = cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
		uninstallMu.Lock()
		uninstallStarted = false
		uninstallMu.Unlock()
	}()
	return nil
}
