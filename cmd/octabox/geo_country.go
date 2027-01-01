package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

const geoPointerURL = "https://raw.githubusercontent.com/iplocate/ip-address-databases/main/ip-to-country/ip-to-country.mmdb"
const geoDataURL = "https://media.githubusercontent.com/media/iplocate/ip-address-databases/main/ip-to-country/ip-to-country.mmdb"
const geoMaxSize = 64 << 20
const geoInterval = 7 * 24 * time.Hour
const geoRetry = time.Hour

var geoPointerPattern = regexp.MustCompile(`(?m)^oid sha256:([0-9a-f]{64})\nsize ([0-9]+)\s*$`)

type geoState struct {
	LastSuccess time.Time `json:"lastSuccess,omitempty"`
	LastAttempt time.Time `json:"lastAttempt,omitempty"`
	Error       string    `json:"error,omitempty"`
	Size        int64     `json:"size,omitempty"`
}
type geoManager struct {
	dir        string
	mu         sync.RWMutex
	db         *maxminddb.Reader
	state      geoState
	running    bool
	client     *http.Client
	pointerURL string
	dataURL    string
}

func newGeoManager(dir string) *geoManager {
	g := &geoManager{dir: dir, pointerURL: geoPointerURL, dataURL: geoDataURL}
	g.client = &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || req.URL.Scheme != "https" || (req.URL.Hostname() != "raw.githubusercontent.com" && req.URL.Hostname() != "media.githubusercontent.com") {
			return errors.New("недопустимое перенаправление")
		}
		return nil
	}}
	if b, err := os.ReadFile(filepath.Join(dir, "geo-country-state.json")); err == nil && len(b) < 8192 {
		_ = json.Unmarshal(b, &g.state)
	}
	if db, err := openGeoDB(filepath.Join(dir, "geo-country.mmdb")); err == nil {
		g.db = db
		if st, e := os.Stat(filepath.Join(dir, "geo-country.mmdb")); e == nil {
			g.state.Size = st.Size()
			if g.state.LastSuccess.IsZero() {
				g.state.LastSuccess = st.ModTime()
			}
		}
	}
	return g
}

type geoRecord struct {
	CountryCode string `maxminddb:"country_code"`
	CountryName string `maxminddb:"country_name"`
}

func openGeoDB(path string) (*maxminddb.Reader, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() < 100000 || st.Size() > geoMaxSize {
		return nil, errors.New("неверный размер базы")
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	var rec geoRecord
	if err = db.Lookup(net.ParseIP("8.8.8.8"), &rec); err != nil || len(rec.CountryCode) != 2 {
		db.Close()
		return nil, errors.New("база не прошла проверку формата и тестового адреса")
	}
	return db, nil
}
func (g *geoManager) lookup(addr string) (string, string) {
	ip := net.ParseIP(addr)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return "", ""
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.db == nil {
		return "", ""
	}
	var rec geoRecord
	if g.db.Lookup(ip, &rec) != nil {
		return "", ""
	}
	code := strings.ToUpper(rec.CountryCode)
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
		return "", ""
	}
	if len(rec.CountryName) > 100 {
		rec.CountryName = ""
	}
	return code, rec.CountryName
}
func (g *geoManager) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.db != nil {
		_ = g.db.Close()
		g.db = nil
	}
}
func (g *geoManager) status() map[string]interface{} {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return map[string]interface{}{"available": g.db != nil, "updating": g.running, "lastSuccess": g.state.LastSuccess, "lastAttempt": g.state.LastAttempt, "error": g.state.Error, "size": g.state.Size}
}
func (g *geoManager) persistLocked() error {
	if err := os.MkdirAll(g.dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(g.state)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(g.dir, ".geo-state-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(g.dir, "geo-country-state.json"))
}
func (g *geoManager) start(ctx context.Context) bool {
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return false
	}
	g.running = true
	g.state.LastAttempt = time.Now()
	g.state.Error = ""
	_ = g.persistLocked()
	g.mu.Unlock()
	go func() {
		err := g.download(ctx)
		g.mu.Lock()
		g.running = false
		if err != nil {
			g.state.Error = err.Error()
			if len(g.state.Error) > 220 {
				g.state.Error = g.state.Error[:220]
			}
		} else {
			g.state.Error = ""
			g.state.LastSuccess = time.Now()
		}
		_ = g.persistLocked()
		g.mu.Unlock()
	}()
	return true
}
func (g *geoManager) download(ctx context.Context) error {
	get := func(u string) (*http.Response, error) {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if e != nil {
			return nil, e
		}
		r, e := g.client.Do(req)
		if e != nil {
			return nil, errors.New("не удалось скачать базу: проверьте интернет и доступ к GitHub")
		}
		if r.StatusCode != http.StatusOK {
			r.Body.Close()
			return nil, fmt.Errorf("сервер базы: HTTP %d", r.StatusCode)
		}
		return r, nil
	}
	p, err := get(g.pointerURL)
	if err != nil {
		return err
	}
	pointer, err := io.ReadAll(io.LimitReader(p.Body, 1025))
	p.Body.Close()
	if err != nil || len(pointer) > 1024 {
		return errors.New("не удалось проверить метаданные базы")
	}
	match := geoPointerPattern.FindStringSubmatch(string(pointer))
	if len(match) != 3 {
		return errors.New("неверные метаданные базы")
	}
	expected, err := strconv.ParseInt(match[2], 10, 64)
	if err != nil || expected < 100000 || expected > geoMaxSize {
		return errors.New("неверный размер базы")
	}
	if err = os.MkdirAll(g.dir, 0700); err != nil {
		return errors.New("не удалось подготовить каталог базы")
	}
	r, err := get(g.dataURL)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.ContentLength > geoMaxSize || (r.ContentLength >= 0 && r.ContentLength != expected) {
		return errors.New("размер базы не совпадает с метаданными")
	}
	f, err := os.CreateTemp(g.dir, ".geo-country-*.tmp")
	if err != nil {
		return errors.New("не удалось создать временный файл базы")
	}
	name := f.Name()
	defer os.Remove(name)
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(r.Body, geoMaxSize+1))
	if err == nil {
		err = f.Sync()
	}
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		return errors.New("не удалось записать базу: проверьте свободное место")
	}
	if n != expected || hex.EncodeToString(hash.Sum(nil)) != match[1] {
		return errors.New("база повреждена или обновилась при загрузке; повторите попытку")
	}
	db, err := openGeoDB(name)
	if err != nil {
		return errors.New("скачанный файл не прошёл проверку базы стран")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err = os.Rename(name, filepath.Join(g.dir, "geo-country.mmdb")); err != nil {
		db.Close()
		return errors.New("не удалось заменить базу")
	}
	old := g.db
	g.db = db
	g.state.Size = n
	if old != nil {
		_ = old.Close()
	}
	return nil
}
func (g *geoManager) due(now time.Time, auto bool) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if !auto || g.running {
		return false
	}
	retry := geoRetry
	if g.db == nil {
		retry = 5 * time.Minute
	}
	if !g.state.LastAttempt.IsZero() && now.Sub(g.state.LastAttempt) < retry {
		return false
	}
	return g.db == nil || g.state.LastSuccess.IsZero() || now.Sub(g.state.LastSuccess) >= geoInterval
}
func (a *App) geoSchedule(ctx context.Context) {
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			settings := a.store.settingsSnapshot()
			if a.geo.due(time.Now(), !settings.PanelDisplay.GeoAutoDisabled) {
				a.geo.start(ctx)
			}
			timer.Reset(time.Minute)
		}
	}
}
func (a *App) geoStatus(w http.ResponseWriter, r *http.Request) {
	if a.geo == nil {
		writeError(w, 503, "база недоступна")
		return
	}
	v := a.geo.status()
	s := a.store.settingsSnapshot()
	v["autoUpdate"] = !s.PanelDisplay.GeoAutoDisabled
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}
func (a *App) geoUpdate(w http.ResponseWriter, r *http.Request) {
	if a.geo == nil {
		writeError(w, 503, "база недоступна")
		return
	}
	if !a.geo.start(a.geoCtx) {
		writeError(w, 409, "загрузка уже выполняется")
		return
	}
	writeJSON(w, 202, map[string]bool{"started": true})
}
