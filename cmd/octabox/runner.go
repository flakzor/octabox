package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var netDialTimeout = net.DialTimeout

type Runner struct {
	logger           *logManager
	opMu             sync.Mutex
	mu               sync.Mutex
	done             chan struct{}
	activeSettings   Settings
	activeProfiles   []Profile
	cmd              *exec.Cmd
	startedAt        time.Time
	lastError        string
	logPath          string
	statsPath        string
	groupController  groupController
	firewallState    string
	natState         string
	recoveryDir      string
	startupDownArmed map[string]string
	plannedStop      bool
	acceptedCmd      *exec.Cmd
	watchdogGen      uint64
	watchdogCancel   context.CancelFunc
	restartCount     int
}

// coreWatchdogDelays: паузы между автоматическими перезапусками ядра после
// неожиданной остановки. После исчерпания списка используется последняя пауза.
var coreWatchdogDelays = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

// coreReadyProbeTimeout: сколько ждём ответа SOCKS-порта после старта ядра.
var coreReadyProbeTimeout = time.Second

func watchdogDelay(n int) time.Duration {
	if n < 0 {
		n = 0
	}
	if n >= len(coreWatchdogDelays) {
		return coreWatchdogDelays[len(coreWatchdogDelays)-1]
	}
	return coreWatchdogDelays[n]
}

// cancelWatchdogLocked отменяет запланированный перезапуск. Вызывается при зажатом r.mu.
func (r *Runner) cancelWatchdogLocked() {
	if r.watchdogCancel != nil {
		r.watchdogCancel()
		r.watchdogCancel = nil
	}
	r.watchdogGen++
}

// armWatchdogLocked ставит новый watchdog и возвращает его контекст и поколение.
// Вызывается при зажатом r.mu.
func (r *Runner) armWatchdogLocked() (context.Context, uint64) {
	r.cancelWatchdogLocked()
	ctx, cancel := context.WithCancel(context.Background())
	r.watchdogCancel = cancel
	r.watchdogGen++
	return ctx, r.watchdogGen
}

var coreRunner = &Runner{}

func (r *Runner) Running() (bool, int, time.Time, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cmd == nil {
		return false, 0, time.Time{}, r.lastError
	}
	return true, r.cmd.Process.Pid, r.startedAt, r.lastError
}

// activeSnapshot is used only while the caller holds App.settingsMu.
func (r *Runner) activeSnapshot() (Settings, []Profile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cloneJSON(r.activeSettings), cloneJSON(r.activeProfiles)
}

// checkCandidate validates a temporary configuration without touching the running core.
func checkCandidate(settings Settings, profiles []Profile) error {
	if _, err := os.Stat(settings.CorePath); err != nil {
		return fmt.Errorf("ядро не найдено: %s", settings.CorePath)
	}
	dir, err := os.MkdirTemp("", "octabox-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path, err := writeConfig(dir, settings, profiles)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, settings.CorePath, "check", "-c", path)
	if _, statErr := os.Stat(settings.ConfigDir); statErr == nil {
		check.Dir = settings.ConfigDir
	}
	applyCoreEnvironment(check)
	output, err := check.CombinedOutput()
	if err != nil {
		return fmt.Errorf("проверка конфигурации: %v: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
func (r *Runner) Start(settings Settings, profiles []Profile) error {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	// Cold start: the runtime attempt checks its own generated config, so a
	// separate candidate preflight would only duplicate that check. Restart
	// still preflights because the old core must survive an invalid candidate.
	r.mu.Lock()
	r.plannedStop = true
	r.cancelWatchdogLocked()
	r.restartCount = 0
	r.mu.Unlock()
	return r.startPrepared(settings, profiles)
}
func (r *Runner) start(settings Settings, profiles []Profile) error {
	if running, _, _, _ := r.Running(); running {
		return fmt.Errorf("ядро уже запущено")
	}
	if err := checkCandidate(settings, profiles); err != nil {
		return err
	}
	return r.startPrepared(settings, profiles)
}

// Каждую попытку проверяем отдельно, а при полном отказе возвращаем все
// ошибки сразу: по одной последней понять, что именно не так, невозможно.
func (r *Runner) startPrepared(settings Settings, profiles []Profile) error {
	var errs []string
	for _, options := range [][2]bool{{true, true}, {false, true}, {true, false}, {false, false}} {
		if err := r.startAttempt(settings, profiles, options[0], options[1]); err == nil {
			return nil
		} else {
			errs = append(errs, err.Error())
		}
	}
	return fmt.Errorf("все варианты запуска ядра неудачны: %s", strings.Join(errs, " | "))
}

func (r *Runner) startAttempt(settings Settings, profiles []Profile, withStats, withGroups bool) error {
	r.mu.Lock()
	running := r.cmd != nil
	r.mu.Unlock()
	if running {
		return fmt.Errorf("ядро уже запущено")
	}
	hasSOCKS := false
	socksPort := 0
	for _, inbound := range effectiveInbounds(settings) {
		if !inbound.Enabled {
			continue
		}
		if inbound.Type == "socks" || inbound.Type == "tun" {
			hasSOCKS = true
		}
		if inbound.Type == "socks" && socksPort == 0 {
			socksPort = inbound.Port
		}
	}
	if withStats && !hasSOCKS {
		return fmt.Errorf("no active supported inbounds")
	}
	configPath, err := writeConfig(settings.ConfigDir, settings, profiles)
	if err != nil {
		return err
	}
	var statsDir, statsPath string
	if withStats {
		if !supportsLocalStats(settings) {
			return fmt.Errorf("core does not advertise local statistics")
		}
		configPath, statsDir, statsPath, err = writeStatsRuntimeConfig(settings, profiles)
		if err != nil {
			return err
		}
	}
	var controller groupController
	if withGroups {
		configPath, statsDir, controller, err = prepareGroupController(settings, profiles, configPath, statsDir)
		if err != nil {
			if statsDir != "" {
				_ = os.RemoveAll(statsDir)
			}
			return err
		}
	}
	if withStats || controller.addr != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		check := exec.CommandContext(ctx, settings.CorePath, "check", "-c", configPath)
		check.Dir = settings.ConfigDir
		applyCoreEnvironment(check)
		_, checkErr := check.CombinedOutput()
		cancel()
		if checkErr != nil {
			if statsDir != "" {
				_ = os.RemoveAll(statsDir)
			}
			return fmt.Errorf("optional runtime config check: %w", checkErr)
		}
	}
	ownedStatsDir := statsDir
	defer func() {
		if ownedStatsDir != "" {
			_ = os.RemoveAll(ownedStatsDir)
		}
	}()
	var logFile *os.File
	var logWriter io.Writer = r.logger
	if r.logger == nil {
		if err = os.MkdirAll(filepath.Dir(settings.LogFile), 0755); err != nil {
			return err
		}
		logFile, err = os.OpenFile(settings.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return err
		}
		logWriter = &boundedLogWriter{file: logFile, limit: 5 << 20}
	}
	armed := map[string]string{}
	if !isUbuntu() {
		records, e := tunStartupDownCandidates(r.recoveryDir, settings, profiles)
		if e != nil {
			if logFile != nil {
				logFile.Close()
			}
			return e
		}
		if len(records) > 0 {
			if e = tunStartupDownCapability(settings.CorePath); e != nil {
				if logFile != nil {
					logFile.Close()
				}
				return e
			}
		}
		for _, v := range records {
			armed[v.InboundID] = v.Name
		}
	}
	cmd := exec.Command(settings.CorePath, "run", "-c", configPath)
	cmd.Dir = settings.ConfigDir
	applyCoreEnvironment(cmd)
	// Never inherit a start-down directive from the panel environment.
	clean := cmd.Env[:0]
	for _, v := range cmd.Env {
		if !strings.HasPrefix(v, "SBX_TUN_START_DOWN_V1=") {
			clean = append(clean, v)
		}
	}
	cmd.Env = clean
	names := make([]string, 0, len(armed))
	for _, name := range armed {
		names = append(names, name)
	}
	if len(names) > 0 {
		cmd.Env = append(cmd.Env, "SBX_TUN_START_DOWN_V1="+strings.Join(names, ","))
	}
	cmd.Stdout = logWriter
	cmd.Stderr = logWriter
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		if logFile != nil {
			logFile.Close()
		}
		return err
	}
	done := make(chan struct{})
	r.mu.Lock()
	r.cmd = cmd
	r.startupDownArmed = armed
	r.statsPath = statsPath
	r.groupController = controller
	r.done = done
	r.startedAt = time.Now()
	r.lastError = ""
	r.mu.Unlock()
	if settings.CorePidFile != "" {
		if identityErr := recordCoreIdentity(settings.CorePidFile, cmd.Process.Pid); identityErr != nil {
			log.Printf("не удалось сохранить данные для аварийной остановки ядра: %v", identityErr)
		}
	}
	ownedStatsDir = "" // cleanup is now owned by the process waiter
	clientNAT, natErr := startClientNAT(settings, cmd.Process.Pid, func(v string) {
		r.mu.Lock()
		if r.cmd == cmd {
			r.natState = v
		}
		r.mu.Unlock()
	})
	if natErr != nil {
		log.Printf("TUN client NAT unavailable: %v", natErr)
	}
	fwStop, fwDone := make(chan struct{}), make(chan struct{})
	if tunFirewallEnabled(settings) {
		go monitorTunFirewall(settings, cmd.Process.Pid, fwStop, fwDone, func(v string) {
			r.mu.Lock()
			if r.cmd == cmd {
				r.firewallState = v
			}
			r.mu.Unlock()
		})
	} else {
		close(fwDone)
	}
	go func() {
		err := cmd.Wait()
		clientNAT.close()
		close(fwStop)
		<-fwDone
		if statsDir != "" {
			_ = os.RemoveAll(statsDir)
		}
		if logFile != nil {
			logFile.Close()
		}
		r.mu.Lock()
		if r.cmd == cmd {
			if err != nil {
				r.lastError = err.Error()
			}
			r.cmd = nil
			r.statsPath = ""
			r.groupController = groupController{}
			r.firewallState = ""
			r.natState = ""
			if settings.CorePidFile != "" {
				_ = os.Remove(settings.CorePidFile)
				_ = os.Remove(settings.CorePidFile + ".identity")
			}
		}
		// Watchdog: ядро, которое успело стартовать и упало не по нашей воле,
		// перезапускается с нарастающей паузой. Плановая остановка (Stop,
		// Restart) и неудачные стартовые попытки сюда не попадают.
		var wctx context.Context
		var gen uint64
		planned := r.plannedStop
		if r.acceptedCmd == cmd && !planned {
			wctx, gen = r.armWatchdogLocked()
		}
		delay := watchdogDelay(r.restartCount)
		r.mu.Unlock()
		if err != nil && !planned {
			log.Printf("ядро завершилось: %v", err)
		}
		if wctx != nil {
			log.Printf("ядро: автоматический перезапуск через %s", delay)
			go r.watchdogRestart(wctx, gen, delay)
		}
		close(done)
	}()
	if err := r.waitCoreReady(done, settings, socksPort); err != nil {
		return err
	}
	r.mu.Lock()
	r.activeSettings = cloneJSON(settings)
	r.activeProfiles = cloneJSON(profiles)
	r.acceptedCmd = cmd
	r.plannedStop = false
	r.mu.Unlock()
	return nil
}

// waitCoreReady: процесс должен пережить короткую начальную фазу, а его
// SOCKS-порт — начать принимать соединения. Одна лишь пауза (прежние 700 мс)
// принимала за успех и ядро, умирающее сразу после старта.
func (r *Runner) waitCoreReady(done <-chan struct{}, settings Settings, socksPort int) error {
	select {
	case <-done:
		return fmt.Errorf("ядро завершилось при запуске; смотрите журнал %s", settings.LogFile)
	case <-time.After(150 * time.Millisecond):
	}
	if socksPort <= 0 {
		return nil
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort))
	deadline := time.Now().Add(coreReadyProbeTimeout)
	for {
		conn, err := netDialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		select {
		case <-done:
			return fmt.Errorf("ядро завершилось при запуске; смотрите журнал %s", settings.LogFile)
		default:
		}
		if time.Now().After(deadline) {
			// Не валим старт из-за медленной готовности порта: ранний выход
			// ядра уже отсекается пробой выше, а watchdog подхватит падение.
			log.Printf("ядро: SOCKS-порт %d ещё не отвечает; продолжаем старт", socksPort)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}
func (r *Runner) Stop() error {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.mu.Lock()
	r.cancelWatchdogLocked()
	r.mu.Unlock()
	return r.stop()
}
func (r *Runner) stop() error {
	r.mu.Lock()
	cmd, done := r.cmd, r.done
	r.plannedStop = true
	r.mu.Unlock()
	if cmd == nil {
		return nil
	}
	pid := cmd.Process.Pid
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
		return err
	}
	select {
	case <-done:
		return nil
	case <-time.After(5 * time.Second):
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	select {
	case <-done:
		return nil
	case <-time.After(3 * time.Second):
		return fmt.Errorf("ядро не завершилось после SIGKILL")
	}
}
func (r *Runner) Restart(settings Settings, profiles []Profile) error {
	r.opMu.Lock()
	defer r.opMu.Unlock()
	if err := checkCandidate(settings, profiles); err != nil {
		running, _, _, _ := r.Running()
		if running {
			return fmt.Errorf("проверка до перезапуска не прошла; прежнее ядро не остановлено: %w", err)
		}
		return fmt.Errorf("проверка до запуска не прошла; ядро остаётся остановленным: %w", err)
	}
	r.mu.Lock()
	wasRunning := r.cmd != nil
	oldSettings := cloneJSON(r.activeSettings)
	oldProfiles := cloneJSON(r.activeProfiles)
	r.mu.Unlock()
	if err := r.stop(); err != nil {
		return err
	}
	if err := r.startPrepared(settings, profiles); err != nil {
		if wasRunning {
			if restore := r.start(oldSettings, oldProfiles); restore != nil {
				return fmt.Errorf("применение: %v; не удалось восстановить старое ядро: %v", err, restore)
			}
			return fmt.Errorf("применение: %v; предыдущее ядро восстановлено", err)
		}
		return err
	}
	return nil
}

// watchdogRestart перезапускает ядро после неожиданной остановки. Работает
// только при том же поколении watchdog и пока остановка не стала плановой.
func (r *Runner) watchdogRestart(ctx context.Context, gen uint64, delay time.Duration) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return
	}
	r.opMu.Lock()
	defer r.opMu.Unlock()
	r.mu.Lock()
	if gen != r.watchdogGen || r.plannedStop {
		r.mu.Unlock()
		return
	}
	settings := cloneJSON(r.activeSettings)
	profiles := cloneJSON(r.activeProfiles)
	r.mu.Unlock()
	if settings.CorePath == "" {
		return
	}
	if err := r.startPrepared(settings, profiles); err != nil {
		log.Printf("ядро: автоматический перезапуск не удался: %v", err)
		return
	}
	r.mu.Lock()
	r.restartCount++
	n := r.restartCount
	r.mu.Unlock()
	log.Printf("ядро: перезапущено автоматически (попытка %d)", n)
}

func (r *Runner) Logs(lines int) (string, error) {
	r.mu.Lock()
	path := r.logPath
	r.mu.Unlock()
	if path == "" {
		path = logPathDefault()
	}
	return tailFile(path, lines)
}

func tailFile(path string, maxLines int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := stat.Size()
	const maxBytes = 256 * 1024
	start := int64(0)
	if size > maxBytes {
		start = size - maxBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	text := string(data)
	if start > 0 {
		if idx := indexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		}
	}
	lines := splitKeep(text, '\n')
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return joinStrings(lines), nil
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func splitKeep(s string, sep byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			out = append(out, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func joinStrings(parts []string) string {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	b := make([]byte, 0, n)
	for _, p := range parts {
		b = append(b, p...)
	}
	return string(b)
}

func (r *Runner) SetLogPath(path string) {
	r.mu.Lock()
	r.logPath = path
	r.mu.Unlock()
}

func (r *Runner) Test(settings Settings, profiles []Profile, target string) (map[string]interface{}, error) {
	return r.testWithProbe(context.Background(), settings, profiles, target, false, "", 0, 0, false)
}
func (r *Runner) SpeedTest(ctx context.Context, settings Settings, profiles []Profile, target string, server ...string) (map[string]interface{}, error) {
	id := ""
	if len(server) > 0 {
		id = server[0]
	}
	if _, ok := lookupSpeedServer(id); !ok {
		return nil, fmt.Errorf("неизвестный сервер скорости")
	}
	return r.SpeedTestWithStreams(ctx, settings, profiles, target, id, 10)
}
func (r *Runner) SpeedTestWithStreams(ctx context.Context, settings Settings, profiles []Profile, target, serverID string, streams int) (map[string]interface{}, error) {
	if _, ok := lookupSpeedServer(serverID); !ok {
		return nil, fmt.Errorf("неизвестный сервер скорости")
	}
	if streams != 1 && streams != 5 && streams != 10 {
		return nil, fmt.Errorf("недопустимое число потоков")
	}
	return r.SpeedTestWithBudget(ctx, settings, profiles, target, serverID, streams, speedTestLimit)
}
func (r *Runner) SpeedTestWithBudget(ctx context.Context, settings Settings, profiles []Profile, target, serverID string, streams int, budget int64) (map[string]interface{}, error) {
	if _, ok := lookupSpeedServer(serverID); !ok {
		return nil, fmt.Errorf("неизвестный сервер скорости")
	}
	if streams != 1 && streams != 5 && streams != 10 {
		return nil, fmt.Errorf("недопустимое число потоков")
	}
	if budget != 100000000 && budget != 300000000 && budget != 500000000 {
		return nil, fmt.Errorf("недопустимый лимит данных")
	}
	return r.testWithProbe(ctx, settings, profiles, target, true, serverID, streams, budget, false)
}
func (r *Runner) testWithProbe(parent context.Context, settings Settings, profiles []Profile, target string, speed bool, serverID string, streams int, budget int64, monitor bool) (map[string]interface{}, error) {
	if target == "" {
		target = settings.Socks.Target
	}
	if target == "block" {
		return map[string]interface{}{"ok": false, "target": "block", "error": "Block запрещает трафик; проверка соединения невозможна"}, nil
	}
	var probeURLs [2]string
	if !speed {
		var e error
		probeURLs, e = testURLPair(settings)
		if e != nil {
			return nil, e
		}
	}
	testProfiles := []Profile{}
	profileName := "direct"
	if groupExists(settings, target) {
		testProfiles = cloneJSON(profiles)
		for i := range testProfiles {
			p := &testProfiles[i]
			if p.Naive != nil && p.Naive.CertificatePath != "" && !filepath.IsAbs(p.Naive.CertificatePath) {
				p.Naive.CertificatePath = filepath.Join(settings.ConfigDir, p.Naive.CertificatePath)
			}
		}
		for _, g := range settings.Groups {
			if "group:"+g.ID == target {
				profileName = g.Name
				break
			}
		}
	} else if target != "direct" {
		p, ok := findProfile(profiles, target)
		if !ok {
			return nil, fmt.Errorf("профиль не найден")
		}
		if _, err := buildOutbound(p); err != nil {
			return nil, err
		}
		p = cloneJSON(p)
		p.Enabled = true
		if p.Naive != nil && p.Naive.CertificatePath != "" && !filepath.IsAbs(p.Naive.CertificatePath) {
			p.Naive.CertificatePath = filepath.Join(settings.ConfigDir, p.Naive.CertificatePath)
		}
		testProfiles = append(testProfiles, p)
		profileName = p.Name
	}
	// Build a temporary config with a loopback SOCKS listener routed to
	// the tested profile (or direct) and no TUN.
	testSettings := settings
	if !groupExists(settings, target) {
		testSettings.Groups = nil
	}
	if testSettings.CertificatePath != "" && !filepath.IsAbs(testSettings.CertificatePath) {
		testSettings.CertificatePath = filepath.Join(settings.ConfigDir, testSettings.CertificatePath)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	secret := make([]byte, 18)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	username, password := "octabox-test", hex.EncodeToString(secret)
	testSettings.Inbounds = []ManagedInbound{{ID: "octabox-test", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: port, Target: target, Username: username, Password: password}}
	testSettings.Socks = InboundSettings{Enabled: true, Listen: "127.0.0.1", Port: port, Target: target}
	testSettings.Tun = TunSettings{Enabled: false}
	testSettings.ClashAPIListen = ""
	config, err := buildConfig(testSettings, testProfiles)
	if err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp("", "octabox-test-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	configPath := filepath.Join(tmpDir, "config.json")
	data, _ := json.MarshalIndent(config, "", "  ")
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		return nil, err
	}
	testTimeout := 25 * time.Second
	if speed {
		testTimeout = 45 * time.Second
	} else if monitor {
		// Monitor probes run through slow routers and links: a temporary core
		// start plus two concurrent site checks must fit with slack, and an
		// exhausted budget is reported as inconclusive, never as failure.
		testTimeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, testTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, settings.CorePath, "run", "-c", configPath)
	cmd.Dir = tmpDir
	applyCoreEnvironment(cmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var logBuf limitedBuffer
	cmd.Stdout = &logBuf
	cmd.Stderr = &logBuf
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}()
	ready := false
	for i := 0; i < 50; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-done:
			done <- err
			return map[string]interface{}{"ok": false, "error": "временное ядро завершилось до запуска SOCKS5", "log": logBuf.String()}, nil
		default:
		}
		conn, err := netDialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err == nil {
			conn.Close()
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		return map[string]interface{}{"ok": false, "error": "не удалось запустить временный SOCKS5", "log": logBuf.String()}, nil
	}
	rootCAs, err := systemCertPool(testSettings)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	var httpCode int
	var downloaded int64
	var duration time.Duration
	var peakMbps float64
	var hasPeak bool
	var siteResults []endpointProbeResult
	var probeUnknown bool
	if speed {
		server, _ := lookupSpeedServer(serverID)
		measuredCtx, stopMeter := startSpeedMeter(ctx, time.Second)
		httpCode, downloaded, duration, err = speedDownloadBudget(measuredCtx, speedTestDuration, streams, budget, func(probeCtx context.Context, amount int64) (int, int64, error) {
			destination := server.target
			if server.streaming {
				destination = strings.Replace(destination, "ckSize=48", fmt.Sprintf("ckSize=%d", (amount+1048575)/1048576), 1)
			}
			status, n, _, probeErr := socksDownloadOptions(probeCtx, port, destination, speedTestDuration, rootCAs, username, password, amount, server.ranged, server.streaming)
			if status == 206 && server.ranged {
				status = 200
			}
			return status, n, probeErr
		})
		peakMbps, hasPeak = stopMeter()
	} else {
		probeTimeout := 15 * time.Second
		if monitor {
			probeTimeout = tunGuardSiteTimeout
		}
		httpCode, err, probeUnknown, siteResults = dualHTTPProbe(ctx, port, probeURLs, probeTimeout, rootCAs, username, password, monitor, socksHTTPProbeContext)
	}
	latency := time.Since(start).Milliseconds()
	select {
	case exitErr := <-done:
		done <- exitErr
		return map[string]interface{}{"ok": false, "error": "временное ядро завершилось во время теста", "log": logBuf.String()}, nil
	default:
	}
	// Allow asynchronous core error logs to arrive before stopping and reading them.
	if err != nil {
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case exitErr := <-done:
		done <- exitErr
	case <-time.After(500 * time.Millisecond):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case exitErr := <-done:
			done <- exitErr
		case <-time.After(time.Second):
		}
	}
	result := map[string]interface{}{
		"ok":        err == nil && httpCode >= 200 && httpCode < 400,
		"latencyMs": latency,
		"httpCode":  httpCode,
		"profile":   profileName,
		"target":    target,
	}
	if !speed {
		result["probes"] = siteResults
		if probeUnknown {
			result["probeLocalFailure"] = true
		}
	}
	if speed {
		selected, _ := lookupSpeedServer(serverID)
		result["server"] = selected.name
		result["streams"] = streams
		result["ok"] = err == nil && httpCode == 200 && downloaded >= 250000 && duration > 0
		result["complete"] = downloaded == budget
		result["limitBytes"] = budget
		result["downloadBytes"] = downloaded
		result["downloadSeconds"] = duration.Seconds()
		if err == nil && duration > 0 && downloaded >= 250000 {
			result["downloadMbps"] = float64(downloaded) * 8 / duration.Seconds() / 1000000
			if hasPeak {
				result["peakMbps"] = peakMbps
			}
		}
	}
	if err != nil {
		result["error"] = err.Error()
		var localErr *probeLocalError
		if errors.As(err, &localErr) {
			result["probeLocalFailure"] = true
		}
	}
	if log := strings.TrimSpace(logBuf.String()); log != "" {
		result["log"] = log
	}
	return result, nil
}

// Keep the same inode as the init script's log handle. Rotating by rename
// would leave another writer appending to an unlinked or archived file.
type boundedLogWriter struct {
	mu    sync.Mutex
	file  *os.File
	limit int64
}

func (w *boundedLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if stat, err := w.file.Stat(); err == nil && stat.Size() >= w.limit {
		// Snapshot at most the last limit bytes. On backup failure, keep the
		// original untouched rather than trading the running tunnel for log loss.
		if src, err := os.Open(w.file.Name()); err == nil {
			if _, err = src.Seek(stat.Size()-w.limit, io.SeekStart); err == nil {
				if data, err := io.ReadAll(io.LimitReader(src, w.limit)); err == nil {
					if err = atomicWrite(w.file.Name()+".1", data, 0600); err == nil {
						_ = w.file.Truncate(0)
					}
				}
			}
			_ = src.Close()
		}
	}
	return w.file.Write(p)
}

type limitedBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > 32*1024 {
		b.buf = b.buf[len(b.buf)-32*1024:]
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

func findProfile(profiles []Profile, id string) (Profile, bool) {
	for _, p := range profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

func (r *Runner) statsSocket(pid int, startedAt time.Time) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cmd == nil || r.cmd.Process.Pid != pid || !r.startedAt.Equal(startedAt) {
		return ""
	}
	return r.statsPath
}

// Startup ownership evidence is process-local: a panel crash discards it.
func (r *Runner) startupWasDownArmed(pid int, id, name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cmd != nil && r.cmd.Process.Pid == pid && r.startupDownArmed[id] == name
}

func tunStartupDownCapability(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("cannot verify start-down core: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if line == "SBX-TUN-START-DOWN-EXCL-V1" {
			return nil
		}
	}
	return fmt.Errorf("core does not support start-down prototype")
}
