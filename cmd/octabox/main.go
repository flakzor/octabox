package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var version = "1.2.11"

//go:embed web
var webFS embed.FS

type App struct {
	tunMonitor                    *tunMonitor
	clients                       *clientManager
	geo                           *geoManager
	geoCtx                        context.Context
	subscriptionMu                sync.Mutex
	subscriptionPreviews          map[string]subscriptionPreview
	subscriptionCleanupPreviews   map[string]subscriptionCleanupPreview
	subscriptionCleanupGeneration uint64
	subscriptionFetch             func(context.Context, string) ([]byte, error)
	store                         *Store
	settingsMu                    sync.Mutex
	autostartPending              bool
	logger                        *logManager
	web                           *webListener
	authData                      authState
	testLimit                     testLimiter
	warningMu                     sync.Mutex
	warningCache                  map[string]warningEntry
	inboundCacheMu                sync.Mutex
	inboundCacheKey               [32]byte
	inboundCacheAt                time.Time
	inboundCacheData              []byte
}

func main() {
	configureSystemCertEnv()
	defaultConfig := os.Getenv("OCTABOX_CONFIG_DIR")
	if defaultConfig == "" {
		defaultConfig = os.Getenv("SBX_CONFIG_DIR")
	}
	if defaultConfig == "" {
		defaultConfig = configDirDefault()
	}
	configDir := flag.String("config-dir", defaultConfig, "каталог конфигурации")
	listen := flag.String("listen", "", "адрес веб-интерфейса (переопределяет settings.json)")
	setPasswordFlag := flag.Bool("set-password", false, "задать пароль панели через SSH")
	lanInterface := flag.String("lan-interface", "", "LAN-интерфейс веб-интерфейса; пусто — доступ по частным адресам и разрешённым подсетям")
	showVersion := flag.Bool("version", false, "версия")
	stopOrphan := flag.Bool("stop-orphan-core", false, "безопасно остановить оставшееся ядро")
	enableAutostart := flag.Bool("enable-installed-autostart", false, "включить автозапуск при установке")
	flag.Parse()
	if *showVersion {
		fmt.Println("octabox", version)
		return
	}
	if *enableAutostart {
		if err := enableInstalledAutostart(*configDir); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *stopOrphan {
		if err := stopRecordedOrphan(*configDir); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *setPasswordFlag {
		if err := setPassword(*configDir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Пароль установлен; действующие сеансы отозваны.")
		return
	}
	coreRunner.recoveryDir = *configDir
	store := NewStore(*configDir)
	if err := store.Load(); err != nil {
		log.Fatalf("загрузка конфигурации: %v", err)
	}
	// Legacy bearer tokens must never remain valid after the upgrade.
	if store.Settings.WebToken != "" {
		if err := store.UpdateSettings(func(s *Settings) { s.WebToken = "" }); err != nil {
			log.Fatalf("удаление старого токена: %v", err)
		}
	}
	if err := os.Remove(filepath.Join(*configDir, "token")); err != nil && !os.IsNotExist(err) {
		log.Fatalf("удаление файла токена: %v", err)
	}
	manager := newLogManager(store.Settings)
	coreRunner.logger = manager
	log.SetOutput(manager)
	if _, err := os.Stat(filepath.Join(*configDir, "password.hash")); os.IsNotExist(err) {
		log.Printf("пароль не задан: создайте его при первом открытии панели в доверенной LAN")
	}
	coreRunner.SetLogPath(store.Settings.LogFile)
	geoCtx, stopGeo := context.WithCancel(context.Background())
	app := &App{store: store, logger: manager, geo: newGeoManager(*configDir), geoCtx: geoCtx}
	app.tunMonitor = newTunMonitor(app)
	go app.tunMonitor.run(geoCtx)
	go app.geoSchedule(geoCtx)
	if !isUbuntu() {
		app.clients = &clientManager{}
		go app.runClientObserver(geoCtx)
	}
	addr := *listen
	if addr == "" {
		addr = store.Settings.WebListen
	}
	if addr == "" {
		addr = "0.0.0.0:9090"
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           withBodyDeadlines(app.lanOnly(*lanInterface, app.hostGuard(app.routes())), standardBodyDeadlines),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("не удалось открыть веб-интерфейс: %v", err)
	}
	app.web = &webListener{server: server, current: listener, overridden: *listen != ""}
	// Remove only our reserved chain left by an abnormal panel exit.
	if !isUbuntu() {
		if _, e := exec.LookPath("iptables"); e == nil {
			if err := clearStaleClientNAT(); err != nil {
				log.Printf("TUN client NAT stale cleanup: %v", err)
			}
			if err := clearTunFirewall(); err != nil {
				log.Printf("TUN firewall cleanup: %v", err)
			}
		}
	}
	if store.Settings.AutoStart {
		app.autostartPending = true // set before the server accepts requests
		go func() {
			time.Sleep(500 * time.Millisecond)
			app.runPendingAutostart()
		}()
	}
	log.Printf("octabox %s: веб-интерфейс http://%s (конфигурация %s)", version, addr, *configDir)
	stopSignals := make(chan os.Signal, 1)
	signal.Notify(stopSignals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed && !errors.Is(err, net.ErrClosed) {
			log.Printf("ошибка веб-интерфейса: %v", err)
		}
	}()
	<-stopSignals
	stopGeo()
	_ = server.Close()
	app.geo.close()
	app.settingsMu.Lock()
	app.autostartPending = false
	_ = coreRunner.Stop()
	app.settingsMu.Unlock()
}

func randomToken() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "version": version})
	})
	mux.HandleFunc("GET /api/setup-status", a.setupStatus)
	mux.HandleFunc("POST /api/setup", a.setupPassword)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.Handle("GET /api/update/github/status", a.auth(http.HandlerFunc(a.githubUpdateStatus)))
	mux.Handle("POST /api/update/github", a.auth(http.HandlerFunc(a.downloadGitHubUpdate)))
	mux.Handle("POST /api/update/upload", a.auth(http.HandlerFunc(a.uploadUpdate)))
	mux.Handle("POST /api/update/install", a.auth(http.HandlerFunc(a.installUpdate)))
	mux.Handle("GET /api/update/status", a.auth(http.HandlerFunc(a.updateStatus)))
	mux.Handle("POST /api/uninstall", a.auth(http.HandlerFunc(a.requestUninstall)))
	mux.Handle("POST /api/change-password", a.auth(http.HandlerFunc(a.changePassword)))
	mux.Handle("GET /api/clients", a.auth(http.HandlerFunc(a.clientList)))
	mux.Handle("POST /api/clients", a.auth(http.HandlerFunc(a.updateClient)))
	mux.Handle("POST /api/clients/delete", a.auth(http.HandlerFunc(a.deleteClient)))
	mux.Handle("GET /api/geo-country", a.auth(http.HandlerFunc(a.geoStatus)))
	mux.Handle("POST /api/geo-country/update", a.auth(http.HandlerFunc(a.geoUpdate)))
	mux.Handle("GET /api/state", a.auth(http.HandlerFunc(a.state)))
	mux.Handle("GET /api/core/status", a.auth(http.HandlerFunc(a.coreStatus)))
	mux.Handle("GET /api/system", a.auth(http.HandlerFunc(a.systemInfo)))
	mux.Handle("POST /api/panel-display", a.auth(http.HandlerFunc(a.updatePanelDisplay)))
	mux.Handle("GET /api/config", a.auth(http.HandlerFunc(a.configPreview)))
	mux.Handle("GET /api/logs", a.auth(http.HandlerFunc(a.logs)))
	mux.Handle("POST /api/logs/clear", a.auth(http.HandlerFunc(a.clearLogs)))
	mux.Handle("GET /api/export", a.auth(http.HandlerFunc(a.exportData)))
	mux.Handle("GET /api/diagnostics", a.auth(http.HandlerFunc(a.diagnostics)))
	mux.Handle("POST /api/restore", a.auth(http.HandlerFunc(a.restoreBackup)))
	mux.Handle("POST /api/subscriptions/cleanup-preview", a.auth(http.HandlerFunc(a.previewSubscriptionCleanup)))
	mux.Handle("POST /api/subscriptions/cleanup-apply", a.auth(http.HandlerFunc(a.applySubscriptionCleanup)))
	mux.Handle("POST /api/subscriptions/preview", a.auth(http.HandlerFunc(a.previewSubscription)))
	mux.Handle("POST /api/subscriptions/apply", a.auth(http.HandlerFunc(a.applySubscription)))
	mux.Handle("POST /api/subscriptions/delete", a.auth(http.HandlerFunc(a.deleteSubscription)))
	mux.Handle("POST /api/subscriptions/edit", a.auth(http.HandlerFunc(a.editSubscription)))
	mux.Handle("POST /api/import", a.auth(http.HandlerFunc(a.importLink)))
	mux.Handle("POST /api/profiles", a.auth(http.HandlerFunc(a.upsertProfile)))
	mux.Handle("PUT /api/profiles/", a.auth(http.HandlerFunc(a.upsertProfile)))
	mux.Handle("DELETE /api/profiles/", a.auth(http.HandlerFunc(a.deleteProfile)))
	mux.Handle("POST /api/inbound-action", a.auth(http.HandlerFunc(a.inboundAction)))
	mux.Handle("GET /api/inbound-status", a.auth(http.HandlerFunc(a.cachedInboundStatus)))
	mux.Handle("GET /api/group-status", a.auth(http.HandlerFunc(a.groupStatus)))
	mux.Handle("GET /api/connections-status", a.auth(http.HandlerFunc(a.connectionStatus)))
	mux.Handle("POST /api/connections/close-all", a.auth(http.HandlerFunc(a.closeConnections)))
	mux.Handle("POST /api/connections/close", a.auth(http.HandlerFunc(a.closeOneConnection)))
	mux.Handle("GET /api/test-status", a.auth(http.HandlerFunc(a.testStatus)))
	mux.Handle("POST /api/settings", a.auth(http.HandlerFunc(a.updateSettings)))
	mux.Handle("POST /api/service/", a.auth(http.HandlerFunc(a.serviceAction)))
	mux.Handle("POST /api/traffic-pattern", a.auth(http.HandlerFunc(a.trafficPattern)))
	mux.Handle("POST /api/test", a.auth(http.HandlerFunc(a.testProfile)))
	mux.Handle("POST /api/speed-test", a.auth(http.HandlerFunc(a.speedTestProfile)))
	mux.Handle("POST /api/link-preview", a.auth(http.HandlerFunc(a.previewProfileLink)))
	mux.Handle("POST /api/link", a.auth(http.HandlerFunc(a.regenerateLink)))
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", staticCacheHeaders(precompressedHandler(static, gzipHandler(http.FileServer(http.FS(static))))))
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Avoid stale scripts/styles mixing with a newly installed backend.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete) {
			expected := "application/json"
			if r.Method == http.MethodPost && r.URL.Path == "/api/update/upload" {
				expected = "application/octet-stream"
			}
			if !requireSameOriginType(w, r, expected) {
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]interface{}{"error": message})
}

func decodeBody(r *http.Request, dst interface{}) error {
	const maxJSONBody = 4 << 20
	if r.ContentLength > maxJSONBody {
		return fmt.Errorf("слишком большой JSON")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody+1))
	if err != nil {
		return err
	}
	if len(data) > maxJSONBody {
		return fmt.Errorf("слишком большой JSON")
	}
	return json.Unmarshal(data, dst)
}

// Lightweight authenticated status for detecting core state changes without
// repeatedly transferring configuration, profiles or other private settings.
// systemInfo is polled by the status page every few seconds; the full
// /api/state snapshot refreshes only on actions, which made the
// memory/CPU card look frozen.
func (a *App) systemInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, readSystemInfo())
}
func (a *App) coreStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	running, pid, startedAt, _ := coreRunner.Running()
	writeJSON(w, http.StatusOK, map[string]interface{}{"running": running, "pid": pid, "startedAt": startedAt})
}

func (a *App) state(w http.ResponseWriter, r *http.Request) {
	settings, profiles := a.store.Snapshot()
	testRunning, testRemaining := a.testLimit.status(time.Now())
	installedVersion, panelNeedsRestart := installedPanelVersion()
	running, pid, startedAt, lastError := coreRunner.Running()
	_, tunErr := os.Stat("/dev/net/tun")
	_, settingsOpkgErr := os.Stat(filepath.Join(a.store.dir, "settings.json-opkg"))
	_, profilesOpkgErr := os.Stat(filepath.Join(a.store.dir, "profiles.json-opkg"))
	settings.WebToken = ""
	a.populateWarnings(profiles)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":             version,
		"platform":            distribution,
		"installedVersion":    installedVersion,
		"panelNeedsRestart":   panelNeedsRestart,
		"opkgConfigWarning":   settingsOpkgErr == nil || profilesOpkgErr == nil,
		"testInProgress":      testRunning,
		"testCooldownSeconds": testRemaining,
		"settings":            settings,
		"profiles":            profiles,
		"outboundMonitor":     a.tunMonitor.statuses(),
		"core": map[string]interface{}{
			"running":   running,
			"pid":       pid,
			"startedAt": startedAt,
			"lastError": lastError,
			"path":      settings.CorePath,
		},
		"tunAvailable": tunErr == nil,
		"system":       readSystemInfo(),
		"now":          time.Now(),
	})
}

func (a *App) exportData(w http.ResponseWriter, r *http.Request) {
	settings, profiles := a.store.Snapshot()
	settings.WebToken = ""
	w.Header().Set("Content-Disposition", `attachment; filename="octabox-backup.json"`)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":  version,
		"settings": settings,
		"profiles": profiles,
	})
}

func (a *App) importLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Link    string `json:"link"`
		Name    string `json:"name"`
		Preview bool   `json:"preview"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	links := splitLinks(body.Link)
	if len(links) == 0 {
		writeError(w, http.StatusBadRequest, "вставьте одну или несколько ссылок")
		return
	}
	imported := []Profile{}
	errorsList := []string{}
	for _, link := range links {
		profile, err := parseAnyLink(link)
		if err != nil {
			errorsList = append(errorsList, err.Error())
			continue
		}
		if body.Name != "" && len(links) == 1 {
			profile.Name = body.Name
		}
		if err := validateProfileInput(*profile); err != nil {
			errorsList = append(errorsList, err.Error())
			continue
		}
		if _, err := buildOutbound(*profile); err != nil {
			errorsList = append(errorsList, err.Error())
			continue
		}
		profile.Warnings = profileWarnings(*profile)
		if !body.Preview {
			if err := a.store.UpsertProfile(profile); err != nil {
				errorsList = append(errorsList, err.Error())
				continue
			}
		}
		imported = append(imported, *profile)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"imported": imported,
		"errors":   errorsList,
	})
}

func splitLinks(text string) []string {
	var links []string
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if line != "" {
			links = append(links, line)
		}
	}
	return links
}

func (a *App) upsertProfile(w http.ResponseWriter, r *http.Request) {
	var profile Profile
	if err := decodeBody(r, &profile); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/api/profiles/") {
		id := strings.TrimPrefix(r.URL.Path, "/api/profiles/")
		if id == "" || profile.ID != id {
			writeError(w, http.StatusBadRequest, "id профиля не совпадает")
			return
		}
	}
	if profile.Type == "" {
		writeError(w, http.StatusBadRequest, "не указан тип профиля")
		return
	}
	if profile.Type == "vmess" {
		old, ok := a.store.GetProfile(profile.ID)
		if !ok || old.Type != "vmess" {
			writeError(w, http.StatusBadRequest, "VMess больше не поддерживается для новых профилей")
			return
		}
	}
	if profile.Name == "" {
		profile.Name = profile.Type
	}
	// Always allow an unchanged invalid legacy profile to be disabled.
	if !profile.Enabled && profile.ID != "" {
		if old, ok := a.store.GetProfile(profile.ID); ok && old.Enabled {
			candidate := cloneJSON(profile)
			candidate.Enabled = true
			candidate.Warnings = nil
			comparison := cloneJSON(old)
			comparison.Warnings = nil
			if reflect.DeepEqual(candidate, comparison) {
				old.Enabled = false
				if err := a.saveProfileApplied(&old, r.URL.Query().Get("apply") == "1"); err != nil {
					writeError(w, 500, err.Error())
					return
				}
				writeJSON(w, 200, map[string]interface{}{"ok": true, "profile": old})
				return
			}
		}
	}
	if profile.Link == "" {
		if link, err := encodeProfileLink(&profile); err == nil {
			profile.Link = link
		}
	}
	// If the user edited the share link, re-parse it so link edits are not
	// just cosmetic. Otherwise keep the structured fields from the form.
	if profile.ID != "" && profile.Link != "" && r.URL.Query().Get("structured") != "1" {
		if old, ok := a.store.GetProfile(profile.ID); ok && old.Link != profile.Link {
			before, after := cloneJSON(old), cloneJSON(profile)
			before.Link, after.Link = "", ""
			before.Name, after.Name = "", ""
			before.Enabled, after.Enabled = false, false
			before.Warnings, after.Warnings = nil, nil
			before.UpdatedAt, after.UpdatedAt = time.Time{}, time.Time{}
			if !reflect.DeepEqual(before, after) {
				writeError(w, http.StatusBadRequest, "Измените ссылку или параметры профиля отдельно, чтобы не потерять изменения")
				return
			}
			parsed, err := parseAnyLink(profile.Link)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			parsed.ID = profile.ID
			parsed.CreatedAt = old.CreatedAt
			parsed.Enabled = profile.Enabled
			if profile.Name != "" {
				parsed.Name = profile.Name
			}
			// Naive share links normally carry no trust anchors. Keep the
			// CA configured in the UI unless the edited link supplies one.
			// These local HY2 settings are not part of the standard share link.
			if parsed.Type == "hysteria2" && old.Hysteria2 != nil && parsed.Hysteria2 != nil {
				parsed.Hysteria2.BBRProfile = old.Hysteria2.BBRProfile
				parsed.Hysteria2.GeckoMinPacketSize = old.Hysteria2.GeckoMinPacketSize
				parsed.Hysteria2.GeckoMaxPacketSize = old.Hysteria2.GeckoMaxPacketSize
			}
			if parsed.Type == "naive" && old.Naive != nil && parsed.Naive != nil {
				parsed.Naive.InsecureConcurrency = old.Naive.InsecureConcurrency
				parsed.Naive.QUICCongestionControl = old.Naive.QUICCongestionControl
				// UoT is a local extension and is not represented by a standard Naive share link.
				parsed.Naive.UDPOverTCP = old.Naive.UDPOverTCP
				if parsed.Naive.Certificate == "" {
					parsed.Naive.Certificate = old.Naive.Certificate
				}
				if parsed.Naive.CertificatePath == "" {
					parsed.Naive.CertificatePath = old.Naive.CertificatePath
				}
			}
			if parsed.Type == "trusttunnel" && old.TrustTunnel != nil && parsed.TrustTunnel != nil {
				parsed.TrustTunnel.HealthCheck = old.TrustTunnel.HealthCheck
				parsed.TrustTunnel.CongestionController = old.TrustTunnel.CongestionController
			}
			profile = *parsed
		}
	}
	// The subscription association is controlled only by subscription operations.
	if previous, exists := a.store.GetProfile(profile.ID); exists {
		profile.SubscriptionID, profile.SubscriptionName = previous.SubscriptionID, previous.SubscriptionName
		profile.SubscriptionSourceHash, profile.SubscriptionMissing = previous.SubscriptionSourceHash, previous.SubscriptionMissing
	} else {
		profile.SubscriptionID, profile.SubscriptionName, profile.SubscriptionSourceHash = "", "", ""
		profile.SubscriptionMissing = false
	}
	if r.URL.Query().Get("structured") == "1" && profile.Link != "" {
		old, exists := a.store.GetProfile(profile.ID)
		if !exists || old.Link != profile.Link {
			parsed, err := parseAnyLink(profile.Link)
			if err != nil || parsed.Type != profile.Type {
				writeError(w, http.StatusBadRequest, "Исходная ссылка не соответствует протоколу профиля")
				return
			}
		}
	}
	if err := validateProfileInput(profile); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if profile.Type == "mieru" {
		if err := validateMieruBindings(profile.Mieru); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if _, err := buildOutbound(profile); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	profile.Warnings = profileWarnings(profile)
	if err := a.saveProfileApplied(&profile, r.URL.Query().Get("apply") == "1"); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "profile": profile})
}

func (a *App) deleteProfile(w http.ResponseWriter, r *http.Request) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	id := strings.TrimPrefix(r.URL.Path, "/api/profiles/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "не указан id")
		return
	}
	if err := a.deleteProfileApplied(id, r.URL.Query().Get("apply") == "1"); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) updateSettings(w http.ResponseWriter, r *http.Request) {
	var incoming Settings
	if err := decodeBody(r, &incoming); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	previous := a.store.settingsSnapshot()
	// Subscriptions are managed by dedicated endpoints, never overwritten by a stale settings form.
	incoming.Subscriptions = previous.Subscriptions
	incoming.PanelDisplay = previous.PanelDisplay
	incoming.WebToken = ""
	if incoming.WebListen == "" {
		incoming.WebListen = "0.0.0.0:9090"
	}
	if err := validateWebListen(incoming.WebListen); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hosts, err := normalizeWebAllowedHosts(incoming.WebAllowedHosts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	incoming.WebAllowedHosts = hosts
	subnets, err := normalizeWebAllowedSubnets(incoming.WebAllowedSubnets)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	incoming.WebAllowedSubnets = subnets
	if incoming.Socks.Port == 0 {
		incoming.Socks.Port = 1080
	}
	if incoming.Tun.Address == "" {
		incoming.Tun.Address = "172.31.250.1/30"
	}
	if incoming.Tun.Stack == "" {
		incoming.Tun.Stack = "gvisor"
	}
	if incoming.Tun.InterfaceName == "" {
		incoming.Tun.InterfaceName = "tun0"
	}
	if incoming.Tun.MTU == 0 {
		incoming.Tun.MTU = 1500
	}
	if incoming.LogLevel == "" {
		incoming.LogLevel = "info"
	}
	switch incoming.LogLevel {
	case "none", "trace", "debug", "info", "warn", "error", "fatal", "panic":
	default:
		writeError(w, 400, "неизвестный уровень журнала")
		return
	}
	if font, ok := normalizeUIFont(incoming.UIFont); ok {
		incoming.UIFont = font
	} else {
		writeError(w, http.StatusBadRequest, "неизвестный шрифт интерфейса: "+incoming.UIFont)
		return
	}
	if incoming.LogMaxSizeMB == 0 {
		incoming.LogMaxSizeMB = 5
	}
	if incoming.LogMaxFiles == 0 {
		incoming.LogMaxFiles = 2
	}
	if _, _, err := logParameters(incoming); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if incoming.TestURL == "" {
		incoming.TestURL = defaultTestURL
	}
	if incoming.TestURL != previous.TestURL {
		if err := validateTestURL(incoming.TestURL); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	if strings.TrimSpace(incoming.TestURL2) == "" {
		incoming.TestURL2 = previous.TestURL2
		if incoming.TestURL2 == "" {
			incoming.TestURL2 = defaultSecondURL(incoming.TestURL)
		}
	}
	if err := validateTestURL(incoming.TestURL2); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if strings.EqualFold(strings.TrimSpace(incoming.TestURL), strings.TrimSpace(incoming.TestURL2)) {
		writeError(w, 400, "URL проверки должны различаться")
		return
	}
	switch strings.ToLower(strings.TrimSpace(incoming.CertificateStore)) {
	case "", "system":
		incoming.CertificateStore = "system"
	case "mozilla":
		incoming.CertificateStore = "mozilla"
	case "chrome":
		incoming.CertificateStore = "chrome"
	case "none":
		incoming.CertificateStore = "none"
	default:
		writeError(w, http.StatusBadRequest, "неизвестное хранилище сертификатов: "+incoming.CertificateStore)
		return
	}
	incoming.Certificate = strings.TrimSpace(incoming.Certificate)
	incoming.CertificatePath = strings.TrimSpace(incoming.CertificatePath)
	if incoming.CorePath == "" {
		incoming.CorePath = corePathDefault()
	}
	if incoming.ConfigDir == "" {
		incoming.ConfigDir = a.store.dir
	}
	if incoming.LogFile == "" {
		incoming.LogFile = logPathDefault()
	}
	if err := validatePlatformInbounds(incoming); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	groupProfiles := a.store.profilesSnapshot()
	if err := validateOutboundMonitoring(incoming, groupProfiles); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if err := validateGroups(incoming, groupProfiles); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	for _, in := range effectiveInbounds(incoming) {
		if strings.HasPrefix(in.Target, "group:") && !groupExists(incoming, in.Target) {
			writeError(w, 400, "группа используется входом; сначала измените привязку")
			return
		}
	}
	if incoming.Inbounds != nil {
		active := false
		for _, inbound := range incoming.Inbounds {
			if inbound.Enabled {
				active = true
				break
			}
		}
		if active {
			profiles := a.store.profilesSnapshot()
			if _, err := buildConfig(incoming, profiles); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}
	var nextListener net.Listener
	if incoming.WebListen != previous.WebListen && a.web != nil {
		var err error
		nextListener, err = a.web.reserve(incoming.WebListen)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		defer func() {
			if nextListener != nil {
				_ = nextListener.Close()
			}
		}()
	}
	wasRunning, _, _, _ := coreRunner.Running()
	apply := r.URL.Query().Get("apply") == "1" || (wasRunning && incoming.LogLevel != previous.LogLevel)
	activeSettings, activeProfiles := coreRunner.activeSnapshot()
	profiles := a.store.profilesSnapshot()
	restarted := false
	if apply {
		if wasRunning {
			skipUnchanged := r.URL.Query().Get("skipUnchanged") == "1"
			if !skipUnchanged || !sameEffectiveCore(activeSettings, activeProfiles, incoming, profiles) {
				if err := coreRunner.Restart(incoming, profiles); err != nil {
					writeError(w, http.StatusBadRequest, err.Error())
					return
				}
				restarted = true
			}
		} else {
			if err := checkCandidate(incoming, profiles); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}
	if err := a.store.UpdateSettings(func(s *Settings) { *s = incoming }); err != nil {
		if restarted {
			if restoreErr := coreRunner.Restart(activeSettings, activeProfiles); restoreErr != nil {
				writeError(w, http.StatusInternalServerError, fmt.Sprintf("ошибка сохранения: %v; откат ядра: %v", err, restoreErr))
				return
			}
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	coreRunner.SetLogPath(incoming.LogFile)
	if a.logger != nil {
		a.logger.Configure(incoming)
	}
	changed := nextListener != nil
	if changed {
		a.web.activate(nextListener)
		nextListener = nil
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true, "webListenChanged": changed, "coreRestarted": restarted, "message": "настройки сохранены",
	})
}

func (a *App) serviceAction(w http.ResponseWriter, r *http.Request) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	action := strings.TrimPrefix(r.URL.Path, "/api/service/")
	settings, profiles := a.store.Snapshot()
	switch action {
	case "start":
		a.autostartPending = false
		if err := coreRunner.Start(settings, profiles); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	case "stop":
		a.autostartPending = false
		if err := coreRunner.Stop(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "restart":
		a.autostartPending = false
		if err := coreRunner.Restart(settings, profiles); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	case "apply":
		if running, _, _, _ := coreRunner.Running(); running {
			if err := coreRunner.Restart(settings, profiles); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		} else if _, err := writeConfig(settings.ConfigDir, settings, profiles); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	default:
		writeError(w, http.StatusNotFound, "неизвестное действие")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) testProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	settings, profiles := a.store.Snapshot()
	if body.Target == "" {
		body.Target = settings.Socks.Target
	}
	if body.Target == "block" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": false, "error": "Block запрещает трафик; проверка соединения невозможна"})
		return
	}
	if body.Target != "" && body.Target != "direct" {
		if _, ok := findProfile(profiles, body.Target); !ok && !groupExists(settings, body.Target) {
			writeError(w, http.StatusBadRequest, "профиль не найден")
			return
		}
	}
	ok, remaining := a.testLimit.start(time.Now())
	if !ok {
		message := "Другая проверка ещё выполняется. Дождитесь её завершения."
		if remaining > 0 {
			message = fmt.Sprintf("Повторная проверка доступна через %d с.", remaining)
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]interface{}{"error": message, "testCooldownSeconds": remaining, "testInProgress": remaining == 0})
		return
	}
	result, err := coreRunner.Test(settings, profiles, body.Target)
	a.testLimit.finish(time.Now())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": err.Error(), "testCooldownSeconds": int(outboundTestCooldown / time.Second)})
		return
	}
	result["testCooldownSeconds"] = int(outboundTestCooldown / time.Second)
	writeJSON(w, http.StatusOK, result)
}

func (a *App) speedTestProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target     string `json:"target"`
		Server     string `json:"server"`
		Streams    int    `json:"streams"`
		LimitBytes int64  `json:"limitBytes"`
	}
	if err := decodeBody(r, &body); err != nil || body.Target == "" || body.Target == "direct" || body.Target == "block" || strings.HasPrefix(body.Target, "group:") {
		writeError(w, 400, "выберите профиль выхода")
		return
	}
	if _, ok := lookupSpeedServer(body.Server); !ok {
		writeError(w, 400, "неизвестный сервер скорости")
		return
	}
	if body.Streams == 0 {
		body.Streams = 10
	}
	if body.Streams != 1 && body.Streams != 5 && body.Streams != 10 {
		writeError(w, 400, "недопустимое число потоков")
		return
	}
	if body.LimitBytes == 0 {
		body.LimitBytes = 500000000
	}
	if body.LimitBytes != 100000000 && body.LimitBytes != 300000000 && body.LimitBytes != 500000000 {
		writeError(w, 400, "недопустимый лимит данных")
		return
	}
	settings, profiles := a.store.Snapshot()
	if _, ok := findProfile(profiles, body.Target); !ok {
		writeError(w, 400, "профиль не найден")
		return
	}
	ok, remaining := a.testLimit.start(time.Now())
	if !ok {
		writeJSON(w, 429, map[string]interface{}{"error": "Другая проверка ещё выполняется", "testCooldownSeconds": remaining, "testInProgress": remaining == 0})
		return
	}
	defer a.testLimit.finish(time.Now())
	result, err := coreRunner.SpeedTestWithBudget(r.Context(), settings, profiles, body.Target, body.Server, body.Streams, body.LimitBytes)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		writeError(w, 400, err.Error())
		return
	}
	result["testCooldownSeconds"] = int(outboundTestCooldown / time.Second)
	writeJSON(w, 200, result)
}

func (a *App) configPreview(w http.ResponseWriter, r *http.Request) {
	settings, profiles := a.store.Snapshot()
	config, err := buildConfig(settings, profiles)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, config)
}

func (a *App) logs(w http.ResponseWriter, r *http.Request) {
	lines := 200
	if value := r.URL.Query().Get("lines"); value != "" {
		if n, err := strconv.Atoi(value); err == nil && n > 0 && n <= 2000 {
			lines = n
		}
	}
	settings := a.store.settingsSnapshot()
	text, err := tailFile(settings.LogFile, lines)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	logError := ""
	if a.logger != nil {
		logError = a.logger.Error()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"log": text, "logError": logError})
}

func (a *App) clearLogs(w http.ResponseWriter, r *http.Request) {
	if !requireSameOriginJSON(w, r) {
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	manager := a.logger
	if manager == nil {
		settings := a.store.settingsSnapshot()
		manager = newLogManager(settings)
	}
	if err := manager.Clear(); err != nil {
		writeError(w, 500, "не удалось очистить журнал: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) regenerateLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный JSON")
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	profile, ok := a.store.GetProfile(body.ID)
	if !ok {
		writeError(w, http.StatusNotFound, "профиль не найден")
		return
	}
	link, err := encodeProfileLink(&profile)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	profile.Link = link
	if err := a.store.UpsertProfile(&profile); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"link": link})
}

// previewProfileLink never changes the original share link or the stored profile.
func (a *App) previewProfileLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, 400, "некорректный JSON")
		return
	}
	profile, ok := a.store.GetProfile(body.ID)
	if !ok {
		writeError(w, 404, "профиль не найден")
		return
	}
	link, err := encodeProfileLink(&profile)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"link": link})
}

func normalizeWebAllowedSubnets(list []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, raw := range list {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return nil, fmt.Errorf("некорректная разрешённая подсеть: %q", raw)
		}
		if c := n.String(); !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, nil
}
func normalizeWebAllowedHosts(list []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, raw := range list {
		h := normalizeHostName(raw)
		if h == "" {
			continue
		}
		if net.ParseIP(h) == nil && !validHostName(h) {
			return nil, fmt.Errorf("некорректное разрешённое имя Host: %q", raw)
		}
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out, nil
}
func validHostName(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}
func validateWebListen(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) == nil {
		return fmt.Errorf("адрес панели: укажите IP и порт, например 0.0.0.0:9090 или [::1]:9090")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("порт панели должен быть от 1 до 65535")
	}
	return nil
}
