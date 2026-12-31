package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const updateDir = "/opt/var/lib/octabox-update"
const updateHelper = "/opt/libexec/octabox/install-update"
const updateMaxSize int64 = 100 << 20

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.+~]+)?$`)

type updateInfo struct {
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
}

func updateLock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("другая операция обновления уже выполняется")
	}
	return f, nil
}
// savePendingPackage публикует проверенный пакет как pending вместе с
// pending.json. Общий путь для загрузки файлом и скачивания с GitHub.
func savePendingPackage(dir, tmp string, info updateInfo) error {
	if err := os.Rename(tmp, filepath.Join(dir, pendingPackageName())); err != nil {
		return fmt.Errorf("не удалось сохранить пакет")
	}
	meta, _ := json.Marshal(info)
	if err := atomicWrite(filepath.Join(dir, "pending.json"), meta, 0600); err != nil {
		_ = os.Remove(filepath.Join(dir, pendingPackageName()))
		return fmt.Errorf("не удалось сохранить сведения о пакете")
	}
	return nil
}

func (a *App) uploadUpdate(w http.ResponseWriter, r *http.Request) {
	a.uploadUpdateIn(w, r, updateDirDefault())
}
func (a *App) uploadUpdateIn(w http.ResponseWriter, r *http.Request, dir string) {
	if filepath.Clean(a.store.dir) != configDirDefault() {
		writeError(w, 400, "обновление доступно только для стандартной установки Entware")
		return
	}
	if r.ContentLength > updateMaxSize {
		writeError(w, 413, "пакет больше 100 МиБ")
		return
	}
	lock, err := updateLock(dir)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	defer lock.Close()
	file, err := os.CreateTemp(dir, "upload-*.tmp")
	if err != nil {
		writeError(w, 500, "не удалось создать временный файл")
		return
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(r.Body, updateMaxSize+1))
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		writeError(w, 400, "не удалось полностью загрузить пакет: "+err.Error())
		return
	}
	if size == 0 || size > updateMaxSize {
		writeError(w, 413, "размер пакета должен быть от 1 байта до 100 МиБ")
		return
	}
	var info updateInfo
	if isUbuntu() {
		info, err = inspectDEB(tmp)
	} else {
		info, err = inspectIPK(tmp)
	}
	if err != nil {
		writeError(w, 400, "неподходящий пакет: "+err.Error())
		return
	}
	info.Size = size
	info.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if err := savePendingPackage(dir, tmp, info); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, info)
}

// Inspect only bounded metadata. The IPK format produced by this project is a
// gzip-compressed tar containing control.tar.gz and data.tar.gz, not ar.
func inspectIPK(path string) (updateInfo, error) {
	var info updateInfo
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return info, fmt.Errorf("ожидается IPK проекта в формате tar.gz")
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 300<<20))
	foundControl, foundData, foundFormat := false, false, false
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return info, e
		}
		name := strings.TrimPrefix(h.Name, "./")
		switch name {
		case "debian-binary":
			if foundFormat || h.Typeflag != tar.TypeReg || h.Size > 16 {
				return info, fmt.Errorf("некорректный debian-binary")
			}
			foundFormat = true
			b, e := io.ReadAll(io.LimitReader(tr, 17))
			if e != nil || strings.TrimSpace(string(b)) != "2.0" {
				return info, fmt.Errorf("неизвестный формат IPK")
			}
		case "data.tar.gz":
			if foundData || h.Typeflag != tar.TypeReg || h.Size <= 0 {
				return info, fmt.Errorf("неверный data.tar.gz")
			}
			foundData = true
		case "control.tar.gz":
			if foundControl || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 2<<20 {
				return info, fmt.Errorf("неверный control.tar.gz")
			}
			foundControl = true
			buf, e := io.ReadAll(io.LimitReader(tr, (2<<20)+1))
			if e != nil {
				return info, e
			}
			info, e = inspectControl(buf)
			if e != nil {
				return info, e
			}
		default:
			return info, fmt.Errorf("неожиданный элемент IPK")
		}
	}
	if !foundData || !foundControl || !foundFormat {
		return info, fmt.Errorf("неполный IPK")
	}
	return info, nil
}
func inspectControl(b []byte) (updateInfo, error) {
	return inspectControlFor(b, "octabox", "aarch64-3.10")
}
func inspectControlFor(b []byte, expectedPackage, expectedArch string) (updateInfo, error) {
	var info updateInfo
	gz, err := gzip.NewReader(strings.NewReader(string(b)))
	if err != nil {
		return info, err
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 8<<20))
	found := false
	fields := map[string]string{}
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return info, e
		}
		if strings.TrimPrefix(h.Name, "./") != "control" {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size > 64<<10 {
			return info, fmt.Errorf("неверный control")
		}
		found = true
		data, e := io.ReadAll(io.LimitReader(tr, (64<<10)+1))
		if e != nil {
			return info, e
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, " ") || line == "" {
				continue
			}
			p := strings.SplitN(line, ":", 2)
			if len(p) != 2 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(p[0]))
			if _, ok := fields[key]; ok {
				return info, fmt.Errorf("повторное поле control")
			}
			fields[key] = strings.TrimSpace(p[1])
		}
	}
	if !found || fields["package"] != expectedPackage || fields["architecture"] != expectedArch || !versionPattern.MatchString(fields["version"]) {
		return info, fmt.Errorf("ожидается пакет %s для %s с корректной версией", expectedPackage, expectedArch)
	}
	info.Version = fields["version"]
	info.Architecture = fields["architecture"]
	return info, nil
}
func (a *App) installUpdate(w http.ResponseWriter, r *http.Request) {
	a.installUpdateIn(w, r, updateDirDefault(), updateHelperDefault(), configDirDefault(), launchUpdateWorker)
}
func (a *App) installUpdateIn(w http.ResponseWriter, r *http.Request, dir, helper, allowedDir string, launch func(string, *os.File, bool, string) error) {
	if filepath.Clean(a.store.dir) != filepath.Clean(allowedDir) {
		writeError(w, 400, "обновление доступно только для стандартной установки Entware")
		return
	}
	var body struct {
		Password         string `json:"password"`
		SHA256           string `json:"sha256"`
		Confirm          bool   `json:"confirm"`
		AllowDowngrade   bool   `json:"allowDowngrade"`
		ConfirmDowngrade bool   `json:"confirmDowngrade"`
	}
	if decodeBody(r, &body) != nil || !body.Confirm || len(body.Password) > 72 || len(body.SHA256) != 64 {
		writeError(w, 400, "подтвердите установку и введите пароль")
		return
	}
	if body.AllowDowngrade && (!body.ConfirmDowngrade || isUbuntu()) {
		writeError(w, 400, "понижение доступно только для Entware и требует отдельного подтверждения")
		return
	}
	ip := clientIP(r)
	a.authData.mu.Lock()
	if a.ipBlockedLocked(ip) {
		a.authData.mu.Unlock()
		writeError(w, 429, "слишком много попыток, повторите позже")
		return
	}
	hash, err := a.currentHash()
	cookie, cerr := r.Cookie("octabox_session")
	sess, ok := session{}, false
	if cerr == nil {
		sess, ok = a.authData.sessions[cookie.Value]
	}
	if err != nil || !ok || time.Now().After(sess.expires) || sess.hash != sha256.Sum256(hash) {
		a.authData.mu.Unlock()
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	a.authData.mu.Unlock()
	// Bcrypt outside the session mutex; the final section below re-validates
	// the hash under both locks (SSH reset may have intervened).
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
	unlock, err := passwordFileLock(a.store.dir)
	if err != nil {
		a.authData.mu.Unlock()
		writeError(w, 500, "не удалось проверить пароль")
		return
	}
	if now, herr := a.currentHash(); herr != nil || string(now) != string(hash) {
		unlock()
		a.authData.mu.Unlock()
		writeError(w, 401, "сеанс истёк; войдите снова")
		return
	}
	a.clearAttemptsLocked(ip)
	unlock()
	a.authData.mu.Unlock()
	lock, err := updateLock(dir)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	defer lock.Close()
	data, err := os.ReadFile(filepath.Join(dir, "pending.json"))
	var info updateInfo
	if err != nil || json.Unmarshal(data, &info) != nil || !versionPattern.MatchString(info.Version) {
		writeError(w, 400, "сначала загрузите пакет")
		return
	}
	f, err := os.Open(filepath.Join(dir, pendingPackageName()))
	if err != nil {
		writeError(w, 400, "загруженный пакет не найден")
		return
	}
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(f, updateMaxSize+1))
	f.Close()
	digest := hex.EncodeToString(h.Sum(nil))
	if err != nil || subtle.ConstantTimeCompare([]byte(digest), []byte(info.SHA256)) != 1 || subtle.ConstantTimeCompare([]byte(digest), []byte(body.SHA256)) != 1 {
		writeError(w, 409, "пакет изменился; загрузите его повторно")
		return
	}
	script, err := os.ReadFile(helper)
	if err != nil || len(script) > 32<<10 {
		writeError(w, 500, "помощник обновления отсутствует")
		return
	}
	worker := filepath.Join(dir, "worker.sh")
	if err = atomicWrite(worker, script, 0700); err != nil {
		writeError(w, 500, "не удалось подготовить установку")
		return
	}
	if err = atomicWrite(filepath.Join(dir, "status.json"), []byte("{\"status\":\"starting\"}\n"), 0600); err != nil {
		writeError(w, 500, "не удалось сохранить состояние")
		return
	}
	if err = launch(worker, lock, body.AllowDowngrade, info.Version); err != nil {
		_ = atomicWrite(filepath.Join(dir, "status.json"), []byte("{\"status\":\"failed\"}\n"), 0600)
		writeError(w, 500, "не удалось запустить установку")
		return
	}
	// Closing our descriptor leaves the inherited FD 3 locked until worker exits.
	writeJSON(w, 202, map[string]interface{}{"started": true, "version": info.Version})
}
func launchUpdateWorker(worker string, lock *os.File, allowDowngrade bool, targetVersion string) error {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer null.Close()
	mode := "normal"
	if allowDowngrade {
		mode = "downgrade"
	}
	cmd := exec.Command("/bin/sh", worker, mode, targetVersion)
	cmd.Env = []string{"PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin = null
	cmd.Stdout = null
	cmd.Stderr = null
	cmd.ExtraFiles = []*os.File{lock}
	if err = cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
func (a *App) updateStatus(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile(filepath.Join(updateDirDefault(), "status.json"))
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, 200, map[string]string{"status": "none"})
		return
	}
	var obj struct {
		Status string `json:"status"`
	}
	if err != nil || len(b) > 1024 || json.Unmarshal(b, &obj) != nil {
		writeError(w, 500, "не удалось прочитать состояние обновления")
		return
	}
	switch obj.Status {
	case "starting", "installing", "succeeded", "failed":
	default:
		writeError(w, 500, "неизвестное состояние обновления")
		return
	}
	writeJSON(w, 200, obj)
}

// Debian ar reader: accept the bounded gzip-control format we generate.
// No package contents or maintainer scripts are executed during inspection.
func inspectDEB(path string) (updateInfo, error) {
	var info updateInfo
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	magic := make([]byte, 8)
	if _, err = io.ReadFull(f, magic); err != nil || string(magic) != "!<arch>\n" {
		return info, fmt.Errorf("ожидается Debian .deb")
	}
	format, control, data := false, false, false
	for {
		var h [60]byte
		n, e := io.ReadFull(f, h[:])
		if e == io.EOF && n == 0 {
			break
		}
		if e != nil {
			return info, fmt.Errorf("повреждён заголовок deb")
		}
		if string(h[58:60]) != "`\n" {
			return info, fmt.Errorf("повреждён заголовок ar")
		}
		name := strings.TrimSuffix(strings.TrimSpace(string(h[:16])), "/")
		sz, e := strconv.ParseInt(strings.TrimSpace(string(h[48:58])), 10, 64)
		if e != nil || sz < 0 || sz > updateMaxSize {
			return info, fmt.Errorf("неверный размер ar")
		}
		switch name {
		case "debian-binary":
			if format || sz > 16 {
				return info, fmt.Errorf("повторный debian-binary")
			}
			format = true
			b := make([]byte, sz)
			if _, e = io.ReadFull(f, b); e != nil || strings.TrimSpace(string(b)) != "2.0" {
				return info, fmt.Errorf("неверный формат deb")
			}
		case "control.tar.gz":
			if control || sz == 0 || sz > 2<<20 {
				return info, fmt.Errorf("неверный control.tar.gz")
			}
			control = true
			b := make([]byte, sz)
			if _, e = io.ReadFull(f, b); e != nil {
				return info, e
			}
			info, e = inspectControlFor(b, "octabox", "amd64")
			if e != nil {
				return info, e
			}
		case "data.tar.gz":
			if data || sz == 0 {
				return info, fmt.Errorf("неверный data.tar.gz")
			}
			data = true
			if _, e = io.CopyN(io.Discard, f, sz); e != nil {
				return info, e
			}
		default:
			return info, fmt.Errorf("неожиданный элемент deb: %s", name)
		}
		if sz%2 != 0 {
			var padding [1]byte
			if _, e = io.ReadFull(f, padding[:]); e != nil {
				return info, e
			}
		}
	}
	if !format || !control || !data {
		return info, fmt.Errorf("неполный deb")
	}
	return info, nil
}
