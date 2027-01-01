package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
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
type ipAttempt struct {
	failures     int
	blockedUntil time.Time
	last         time.Time
}
type authState struct {
	mu       sync.Mutex
	sessions map[string]session
	attempts map[string]*ipAttempt
}

// Bcrypt is deliberately expensive; bound how many verifications run at once
// so a few login attempts cannot saturate a weak router CPU.
var bcryptSem = make(chan struct{}, 2)

func acquireBcrypt() bool {
	select {
	case bcryptSem <- struct{}{}:
		return true
	case <-time.After(10 * time.Second):
		return false
	}
}
func releaseBcrypt() { <-bcryptSem }

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return strings.ToLower(host)
	}
	return strings.ToLower(r.RemoteAddr)
}

// ipBlockedLocked reports whether ip is currently locked out. Caller holds mu.
func (a *App) ipBlockedLocked(ip string) bool {
	att := a.authData.attempts[ip]
	if att == nil {
		return false
	}
	if !att.blockedUntil.IsZero() && time.Now().Before(att.blockedUntil) {
		return true
	}
	if !att.blockedUntil.IsZero() {
		att.blockedUntil = time.Time{}
		att.failures = 0
	}
	return false
}

// recordFailureLocked counts a failed attempt from ip. Caller holds mu.
func (a *App) recordFailureLocked(ip string) {
	if a.authData.attempts == nil {
		a.authData.attempts = map[string]*ipAttempt{}
	}
	if len(a.authData.attempts) > 512 {
		cutoff := time.Now().Add(-15 * time.Minute)
		for k, v := range a.authData.attempts {
			if v.last.Before(cutoff) && !time.Now().Before(v.blockedUntil) {
				delete(a.authData.attempts, k)
			}
		}
	}
	att := a.authData.attempts[ip]
	if att == nil {
		att = &ipAttempt{}
		a.authData.attempts[ip] = att
	}
	att.failures++
	att.last = time.Now()
	if att.failures >= 5 {
		att.blockedUntil = time.Now().Add(time.Minute)
		att.failures = 0
	}
}

// clearAttemptsLocked resets the counter for ip. Caller holds mu.
func (a *App) clearAttemptsLocked(ip string) {
	delete(a.authData.attempts, ip)
}

func (a *App) passwordFile() string { return filepath.Join(a.store.dir, "password.hash") }
func setPassword(dir string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("необходим интерактивный SSH-терминал")
	}
	fmt.Fprint(os.Stderr, "Новый пароль (не менее 8 символов): ")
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
	if len(p) < 8 || len(p) > 72 {
		return errors.New("пароль должен содержать от 8 до 72 байт")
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
	ip := clientIP(r)
	a.authData.mu.Lock()
	blocked := a.ipBlockedLocked(ip)
	a.authData.mu.Unlock()
	if blocked {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := a.currentHash()
	if err != nil {
		writeError(w, 403, "пароль ещё не задан: откройте страницу первоначальной настройки")
		return
	}
	// Bcrypt runs outside the session mutex: while it hashes, every other
	// authenticated request would otherwise stall behind auth().
	if !acquireBcrypt() {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, []byte(body.Password))
	releaseBcrypt()
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	if compareErr != nil {
		a.recordFailureLocked(ip)
		writeError(w, 401, "неверный пароль")
		return
	}
	a.clearAttemptsLocked(ip)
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

// lanAllowed decides whether a direct connection may reach the panel.
// Forwarded headers are deliberately ignored. Allowed, in order:
// loopback-to-loopback; a source inside an operator-configured subnet
// (e.g. a work VPN range — added explicitly in settings); a private
// source whose destination address belongs to the configured LAN
// interface (ifaceIPs non-empty: the strict mode the Keenetic init
// script enables via -lan-interface); and, as the compatibility
// fallback when no interface is configured, the historical rule
// "both endpoints private". Note net.IP.IsPrivate excludes the CGNAT
// shared space (100.64/10), but an ISP handing the router an RFC1918
// WAN address would still pass the fallback — hence the interface mode.
func lanAllowed(remote, local string, ifaceIPs []net.IP, subnets []*net.IPNet) bool {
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
	for _, n := range subnets {
		if n.Contains(rip) {
			return true
		}
		if rip4 := rip.To4(); rip4 != nil && n.Contains(rip4) {
			return true
		}
	}
	if len(ifaceIPs) > 0 {
		for _, ip := range ifaceIPs {
			if ip.Equal(lip) {
				return rip.IsPrivate()
			}
		}
		return false
	}
	return rip.IsPrivate() && lip.IsPrivate()
}

// interfaceIPs resolves the current addresses of a named interface.
func interfaceIPs(name string) []net.IP {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return nil
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, a := range addrs {
		switch v := a.(type) {
		case *net.IPNet:
			out = append(out, v.IP)
		case *net.IPAddr:
			out = append(out, v.IP)
		}
	}
	return out
}
// normalizeHostName reduces a Host header value or configured name to a bare
// lower-case hostname/IP: port and brackets dropped, zone stripped.
func normalizeHostName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.Trim(s, "[]")
	if i := strings.Index(s, "%"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}

func hostAllowed(r *http.Request, listen string, extra []string) bool {
	host := normalizeHostName(r.Host)
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil || host == "localhost" {
		return true
	}
	if lh := normalizeHostName(listen); lh != "" && lh != "0.0.0.0" && lh != "::" && host == lh {
		return true
	}
	for _, name := range extra {
		if host == normalizeHostName(name) {
			return true
		}
	}
	return false
}

// hostGuard rejects requests whose Host is neither an IP literal, localhost,
// the configured listen hostname nor an explicitly allowed name. Without it
// a DNS-rebinding page (its domain resolving to the router) looks same-origin
// to every header check and can drive the panel from the victim's browser —
// including setting the first password on a fresh install.
func (a *App) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		listen, hosts := a.store.webSurface()
		if !hostAllowed(r, listen, hosts) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) lanOnly(iface string, next http.Handler) http.Handler {
	if iface != "" && len(interfaceIPs(iface)) == 0 {
		log.Printf("LAN-интерфейс %s не найден: панель доступна по правилам частных адресов и разрешённых подсетей", iface)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		var ifaceIPs []net.IP
		if iface != "" {
			ifaceIPs = interfaceIPs(iface)
		}
		var subnets []*net.IPNet
		if a.store != nil {
			subnets = a.store.webAllowedSubnets()
		}
		if !ok || !lanAllowed(r.RemoteAddr, local.String(), ifaceIPs, subnets) {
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
	if len(body.Password) < 8 || len(body.Password) > 72 {
		writeError(w, 400, "пароль должен содержать от 8 до 72 байт")
		return
	}
	if body.Password != body.Confirm {
		writeError(w, 400, "пароли не совпадают")
		return
	}
	// Hash generation is slow; do it before taking the session mutex.
	if !acquireBcrypt() {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), 12)
	releaseBcrypt()
	if err != nil {
		writeError(w, 500, "не удалось создать пароль")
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
	if len(body.Password) < 8 || len(body.Password) > 72 {
		writeError(w, 400, "новый пароль должен содержать от 8 до 72 байт")
		return
	}
	if body.Password != body.Confirm {
		writeError(w, 400, "новые пароли не совпадают")
		return
	}
	ip := clientIP(r)
	// Snapshot the hash and session under the mutex, then release it: bcrypt
	// comparison and generation below are far too slow to run while holding
	// the session lock shared with every authenticated request.
	a.authData.mu.Lock()
	if a.ipBlockedLocked(ip) {
		a.authData.mu.Unlock()
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	oldHash, err := a.currentHash()
	if err != nil {
		a.authData.mu.Unlock()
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
		a.authData.mu.Unlock()
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	a.authData.mu.Unlock()
	if !acquireBcrypt() {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	compareErr := bcrypt.CompareHashAndPassword(oldHash, []byte(body.Current))
	releaseBcrypt()
	if compareErr != nil {
		a.authData.mu.Lock()
		a.recordFailureLocked(ip)
		a.authData.mu.Unlock()
		writeError(w, 403, "текущий пароль неверен")
		return
	}
	if !acquireBcrypt() {
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), 12)
	releaseBcrypt()
	if err != nil {
		writeError(w, 500, "не удалось создать пароль")
		return
	}
	// Final section under both locks: re-validate the session (it may have
	// been revoked meanwhile) and detect a password reset through SSH during
	// the expensive hash calculations.
	a.authData.mu.Lock()
	defer a.authData.mu.Unlock()
	unlock, err := passwordFileLock(a.store.dir)
	if err != nil {
		writeError(w, 500, "не удалось заблокировать файл пароля")
		return
	}
	defer unlock()
	cookie, cookieErr = r.Cookie("octabox_session")
	sess, valid = session{}, false
	if cookieErr == nil {
		sess, valid = a.authData.sessions[cookie.Value]
	}
	if !valid || time.Now().After(sess.expires) || sess.hash != sha256.Sum256(oldHash) {
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	if now, err := a.currentHash(); err != nil || !bytes.Equal(now, oldHash) {
		writeError(w, 409, "пароль уже изменён; войдите снова")
		return
	}
	if err = writePasswordReplacement(a.passwordFile(), hash); err != nil {
		writeError(w, 500, "не удалось сохранить пароль")
		return
	}
	a.authData.sessions = make(map[string]session)
	a.clearAttemptsLocked(ip)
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
