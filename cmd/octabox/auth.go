package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

type session struct {
	hash    [32]byte
	expires time.Time
}
type authState struct {
	mu           sync.Mutex
	sessions     map[string]session
	failures     int
	blockedUntil time.Time
}

func (a *App) passwordFile() string { return filepath.Join(a.store.dir, "password.hash") }
func setPassword(dir string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("необходим интерактивный SSH-терминал")
	}
	fmt.Fprint(os.Stderr, "Новый пароль (не менее 12 символов): ")
	p, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer func() {
		for i := range p {
			p[i] = 0
		}
	}()
	if len(p) < 12 || len(p) > 72 {
		return errors.New("пароль должен содержать от 12 до 72 байт")
	}
	fmt.Fprint(os.Stderr, "Повторите пароль: ")
	q, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer func() {
		for i := range q {
			q[i] = 0
		}
	}()
	if !bytes.Equal(p, q) {
		return errors.New("пароли не совпадают")
	}
	hash, err := bcrypt.GenerateFromPassword(p, 12)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	unlock, err := passwordFileLock(dir)
	if err != nil {
		return err
	}
	defer unlock()
	return writePasswordReplacement(filepath.Join(dir, "password.hash"), hash)
}
func (a *App) currentHash() ([]byte, error) { return os.ReadFile(a.passwordFile()) }
func (a *App) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("octabox_session")
		if err != nil {
			writeError(w, 401, "войдите с паролем")
			return
		}
		hash, err := a.currentHash()
		if err != nil {
			writeError(w, 401, "пароль не задан")
			return
		}
		digest := sha256.Sum256(hash)
		a.authData.mu.Lock()
		s, ok := a.authData.sessions[cookie.Value]
		if ok && (time.Now().After(s.expires) || s.hash != digest) {
			delete(a.authData.sessions, cookie.Value)
			ok = false
		}
		a.authData.mu.Unlock()
		if !ok {
			writeError(w, 401, "войдите с паролем")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeError(w, 415, "нужен JSON")
		return
	}
	// Never hold the session mutex while reading an untrusted network body.
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeBody(r, &body); err != nil || len(body.Password) > 72 {
		writeError(w, 400, "некорректный запрос")
		return
	}
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	if time.Now().Before(a.authData.blockedUntil) {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := a.currentHash()
	if err != nil {
		writeError(w, 403, "пароль ещё не задан: откройте страницу первоначальной настройки")
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(body.Password)) != nil {
		a.authData.failures++
		if a.authData.failures >= 5 {
			a.authData.blockedUntil = time.Now().Add(time.Minute)
			a.authData.failures = 0
		}
		writeError(w, 401, "неверный пароль")
		return
	}
	a.authData.failures = 0
	token, err := randomToken()
	if err != nil {
		writeError(w, 500, "ошибка создания сессии")
		return
	}
	if a.authData.sessions == nil {
		a.authData.sessions = make(map[string]session)
	}
	now := time.Now()
	for k, s := range a.authData.sessions {
		if now.After(s.expires) || s.hash != sha256.Sum256(hash) {
			delete(a.authData.sessions, k)
		}
	}
	if len(a.authData.sessions) >= 128 {
		writeError(w, 429, "слишком много сессий")
		return
	}
	expiry := now.Add(12 * time.Hour)
	a.authData.sessions[token] = session{sha256.Sum256(hash), expiry}
	http.SetCookie(w, &http.Cookie{Name: "octabox_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: expiry})
	writeJSON(w, 200, map[string]interface{}{"ok": true})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("octabox_session"); err == nil {
		a.authData.mu.Lock()
		delete(a.authData.sessions, c.Value)
		a.authData.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "octabox_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]interface{}{"ok": true})
}

// Only direct connections between loopback endpoints or between RFC1918 / ULA
// addresses are allowed. Forwarded headers are deliberately ignored. This is
// not an interface/firewall check: private addresses can also exist on WAN.
func lanAllowed(remote, local string, _ []net.Addr) bool {
	rh, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	lh, _, err := net.SplitHostPort(local)
	if err != nil {
		return false
	}
	rip := net.ParseIP(strings.Split(rh, "%")[0])
	lip := net.ParseIP(strings.Split(lh, "%")[0])
	if rip == nil || lip == nil {
		return false
	}
	if rip.IsLoopback() && lip.IsLoopback() {
		return true
	}
	return rip.IsPrivate() && lip.IsPrivate()
}
func lanOnly(_ string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		if !ok || !lanAllowed(r.RemoteAddr, local.String(), nil) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// setupStatus never exposes the hash. A filesystem error is not treated as an
// unconfigured installation: the safe outcome is to fail closed.
func (a *App) setupStatus(w http.ResponseWriter, r *http.Request) {
	_, err := os.Lstat(a.passwordFile())
	if err == nil {
		writeJSON(w, 200, map[string]interface{}{"needsSetup": false, "platform": distribution})
		return
	}
	if os.IsNotExist(err) {
		writeJSON(w, 200, map[string]interface{}{"needsSetup": true, "platform": distribution})
		return
	}
	writeError(w, 500, "не удалось проверить состояние пароля")
}
func requireSameOriginJSON(w http.ResponseWriter, r *http.Request) bool {
	return requireSameOriginType(w, r, "application/json")
}
func requireSameOriginType(w http.ResponseWriter, r *http.Request, expected string) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != expected {
		message := "неподдерживаемый тип запроса"
		if expected == "application/json" {
			message = "нужен JSON"
		}
		writeError(w, 415, message)
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeError(w, 403, "запрос с другого сайта запрещён")
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, e := url.Parse(origin)
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if e != nil || u.Scheme != scheme || !strings.EqualFold(u.Host, r.Host) || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			writeError(w, 403, "источник запроса не совпадает с адресом панели")
			return false
		}
	}
	return true
}

func (a *App) setupPassword(w http.ResponseWriter, r *http.Request) {
	if !requireSameOriginJSON(w, r) {
		return
	}
	// Read network data before acquiring the shared session and password locks.
	var body struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, 400, "некорректный запрос")
		return
	}
	if len(body.Password) < 12 || len(body.Password) > 72 {
		writeError(w, 400, "пароль должен содержать от 12 до 72 байт")
		return
	}
	if body.Password != body.Confirm {
		writeError(w, 400, "пароли не совпадают")
		return
	}
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	unlock, err := passwordFileLock(a.store.dir)
	if err != nil {
		writeError(w, 500, "не удалось заблокировать файл пароля")
		return
	}
	defer unlock()
	if _, err := os.Lstat(a.passwordFile()); err == nil {
		writeError(w, 409, "пароль уже установлен; войдите в панель")
		return
	} else if !os.IsNotExist(err) {
		writeError(w, 500, "не удалось проверить состояние пароля")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), 12)
	if err != nil {
		writeError(w, 500, "не удалось создать пароль")
		return
	}
	// Publish without replacement; unlike Rename, Link cannot overwrite a
	// password concurrently set by another setup request or the SSH command.
	f, err := os.CreateTemp(a.store.dir, ".password-setup-*")
	if err != nil {
		writeError(w, 500, "не удалось сохранить пароль")
		return
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(hash)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		writeError(w, 500, "не удалось сохранить пароль")
		return
	}
	if err = os.Link(name, a.passwordFile()); err != nil {
		if os.IsExist(err) {
			writeError(w, 409, "пароль уже установлен; войдите в панель")
		} else {
			writeError(w, 500, "не удалось сохранить пароль")
		}
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// changePassword requires an authenticated session and the current password.
func (a *App) changePassword(w http.ResponseWriter, r *http.Request) {
	if !requireSameOriginJSON(w, r) {
		return
	}
	// A slow client must not hold the session or password-file lock.
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := decodeBody(r, &body); err != nil || len(body.Current) > 72 {
		writeError(w, 400, "некорректный запрос")
		return
	}
	if len(body.Password) < 12 || len(body.Password) > 72 {
		writeError(w, 400, "новый пароль должен содержать от 12 до 72 байт")
		return
	}
	if body.Password != body.Confirm {
		writeError(w, 400, "новые пароли не совпадают")
		return
	}
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	unlock, err := passwordFileLock(a.store.dir)
	if err != nil {
		writeError(w, 500, "не удалось заблокировать файл пароля")
		return
	}
	defer unlock()
	if time.Now().Before(a.authData.blockedUntil) {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	oldHash, err := a.currentHash()
	if err != nil {
		writeError(w, 500, "не удалось проверить пароль")
		return
	}
	// The session may have been revoked while the request body was arriving.
	cookie, cookieErr := r.Cookie("octabox_session")
	var sess session
	var valid bool
	if cookieErr == nil {
		sess, valid = a.authData.sessions[cookie.Value]
	}
	if !valid || time.Now().After(sess.expires) || sess.hash != sha256.Sum256(oldHash) {
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	if bcrypt.CompareHashAndPassword(oldHash, []byte(body.Current)) != nil {
		a.authData.failures++
		if a.authData.failures >= 5 {
			a.authData.failures = 0
			a.authData.blockedUntil = time.Now().Add(time.Minute)
		}
		writeError(w, 403, "текущий пароль неверен")
		return
	}
	a.authData.failures = 0
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), 12)
	if err != nil {
		writeError(w, 500, "не удалось создать пароль")
		return
	}
	// Detect a password reset through SSH during the expensive hash calculation.
	if now, err := a.currentHash(); err != nil || !bytes.Equal(now, oldHash) {
		writeError(w, 409, "пароль уже изменён; войдите снова")
		return
	}
	if err = writePasswordReplacement(a.passwordFile(), hash); err != nil {
		writeError(w, 500, "не удалось сохранить пароль")
		return
	}
	a.authData.sessions = make(map[string]session)
	http.SetCookie(w, &http.Cookie{Name: "octabox_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func writePasswordReplacement(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".password-change-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Share a process-independent lock between the web service and SSH reset.
func passwordFileLock(dir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, "password.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil
}
