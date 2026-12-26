package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// One temporary core, one authenticated local SOCKS inbound per member. It
// avoids four full core processes and their repeated startup overhead. A
// missing listener, startup failure, exit or local error is inconclusive.
func tunGuardGroupCoreProbe(parent context.Context, s Settings, profiles []Profile, target string) tunGuardObservation {
	group, err := guardedGroupFor(s, profiles, target)
	if err != nil || parent.Err() != nil {
		return tunGuardUnknown
	}
	urls, err := testURLPair(s)
	if err != nil {
		return tunGuardUnknown
	}
	testSettings := s
	testSettings.Groups = nil
	testSettings.Inbounds = nil
	testSettings.Tun = TunSettings{Enabled: false}
	testSettings.ClashAPIListen = ""
	if testSettings.CertificatePath != "" && !filepath.IsAbs(testSettings.CertificatePath) {
		testSettings.CertificatePath = filepath.Join(s.ConfigDir, testSettings.CertificatePath)
	}
	selected := cloneJSON(group.Members)
	for i := range selected {
		if selected[i].Naive != nil && selected[i].Naive.CertificatePath != "" && !filepath.IsAbs(selected[i].Naive.CertificatePath) {
			selected[i].Naive.CertificatePath = filepath.Join(s.ConfigDir, selected[i].Naive.CertificatePath)
		}
	}
	secret := make([]byte, 18)
	if _, err = rand.Read(secret); err != nil {
		return tunGuardUnknown
	}
	username, password := "octabox-test", hex.EncodeToString(secret)
	listeners := make([]net.Listener, 0, len(selected))
	ports := make([]int, 0, len(selected))
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for i, p := range selected {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			return tunGuardUnknown
		}
		listeners = append(listeners, l)
		port := l.Addr().(*net.TCPAddr).Port
		ports = append(ports, port)
		testSettings.Inbounds = append(testSettings.Inbounds, ManagedInbound{ID: fmt.Sprintf("group-probe-%d", i), Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: port, Target: p.ID, Username: username, Password: password})
	}
	testSettings.Socks = InboundSettings{}
	config, err := buildConfig(testSettings, selected)
	if err != nil {
		return tunGuardUnknown
	}
	dir, err := os.MkdirTemp("", "octabox-group-probe-")
	if err != nil {
		return tunGuardUnknown
	}
	defer os.RemoveAll(dir)
	data, err := json.Marshal(config)
	if err != nil {
		return tunGuardUnknown
	}
	path := filepath.Join(dir, "config.json")
	if os.WriteFile(path, data, 0600) != nil {
		return tunGuardUnknown
	}
	roots, err := systemCertPool(testSettings)
	if err != nil {
		return tunGuardUnknown
	}
	// Two concurrent site requests per member share the site-timeout budget.
	// Large groups require multiple batches. Reserve time for one temporary
	// core to start.
	batches := (len(ports) + maxGroupProbeConcurrency - 1) / maxGroupProbeConcurrency
	ctx, cancel := context.WithTimeout(parent, time.Duration(15+9*batches)*time.Second)
	defer cancel()
	for _, l := range listeners {
		l.Close()
	}
	listeners = nil
	cmd := exec.CommandContext(ctx, s.CorePath, "run", "-c", path)
	cmd.Dir = dir
	applyCoreEnvironment(cmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var logs limitedBuffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if cmd.Start() != nil {
		return tunGuardUnknown
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}()
	// Sing-box binds listeners during startup. A failed readiness check must not
	// be interpreted as an outbound failure.
	ready := false
	for i := 0; i < 50; i++ {
		select {
		case <-ctx.Done():
			return tunGuardUnknown
		case <-done:
			return tunGuardUnknown
		default:
		}
		all := true
		for _, port := range ports {
			conn, e := netDialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
			if e != nil {
				all = false
				break
			}
			conn.Close()
		}
		if all {
			ready = true
			break
		}
		select {
		case <-ctx.Done():
			return tunGuardUnknown
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !ready {
		return tunGuardUnknown
	}
	probeCtx, stop := context.WithCancel(ctx)
	defer stop()
	jobs := make(chan int, len(ports))
	results := make(chan tunGuardObservation, len(ports))
	for _, port := range ports {
		jobs <- port
	}
	close(jobs)
	workers := len(ports)
	if workers > maxGroupProbeConcurrency {
		workers = maxGroupProbeConcurrency
	}
	for i := 0; i < workers; i++ {
		go func() {
			for port := range jobs {
				if probeCtx.Err() != nil {
					return
				}
				code, e, unknown, _ := dualHTTPProbe(probeCtx, port, urls, tunGuardSiteTimeout, roots, username, password, true, socksHTTPProbeContext)
				obs := tunGuardFailure
				if e == nil && code >= 200 && code < 400 {
					obs = tunGuardSuccess
				} else if unknown || probeCtx.Err() != nil {
					obs = tunGuardUnknown
				}
				select {
				case results <- obs:
				case <-probeCtx.Done():
					return
				}
			}
		}()
	}
	unknown := false
	for range ports {
		select {
		case <-ctx.Done():
			return tunGuardUnknown
		case <-done:
			return tunGuardUnknown
		case obs := <-results:
			if obs == tunGuardSuccess {
				select {
				case <-done:
					return tunGuardUnknown
				default:
					return tunGuardSuccess
				}
			}
			if obs != tunGuardFailure {
				unknown = true
			}
		}
	}
	select {
	case <-done:
		return tunGuardUnknown
	default:
	}
	if unknown {
		return tunGuardUnknown
	}
	return tunGuardFailure
}
