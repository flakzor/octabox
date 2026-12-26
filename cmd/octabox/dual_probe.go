package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"
)

func testURLPair(settings Settings) ([2]string, error) {
	first, second := settings.TestURL, settings.TestURL2
	if second == "" {
		second = defaultSecondURL(first)
	}
	if err := validateTestURL(first); err != nil {
		return [2]string{}, err
	}
	if err := validateTestURL(second); err != nil {
		return [2]string{}, err
	}
	if strings.EqualFold(strings.TrimSpace(first), strings.TrimSpace(second)) {
		return [2]string{}, fmt.Errorf("URL проверки должны различаться")
	}
	return [2]string{first, second}, nil
}

// Monitor probes cross slow routers and links: one site must get more than a
// typical TLS+HTTP round trip, while a stalled reply stays bounded. A stalled
// reply is a confirmed failure, and the monitor schedules its confirmation
// probe a full window later, so slow transients cannot flap the interface.
const tunGuardSiteTimeout = 8 * time.Second

type endpointProbeResult struct {
	Site      int    `json:"site"`
	Status    string `json:"status"`
	HTTPCode  int    `json:"httpCode,omitempty"`
	LatencyMS int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}
type endpointProbeOutcome struct {
	endpointProbeResult
	err error
}
type httpProbeFunc func(context.Context, int, string, time.Duration, *x509.CertPool, string, string) (int, error)

// Both HTTP requests run at the same time through a single temporary SOCKS
// core. For monitor checks one success is enough and the other is cancelled;
// a manual test waits for both so the user can see both results.
func dualHTTPProbe(ctx context.Context, port int, urls [2]string, timeout time.Duration, roots *x509.CertPool, username, password string, earlySuccess bool, probe httpProbeFunc) (int, error, bool, []endpointProbeResult) {
	if probe == nil {
		return 0, fmt.Errorf("не удалось подготовить проверку"), true, nil
	}
	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan endpointProbeOutcome, 2)
	for i, url := range urls {
		i, url := i, url
		go func() {
			started := time.Now()
			code, err := probe(probeCtx, port, url, timeout, roots, username, password)
			status := "failure"
			var local *probeLocalError
			if err == nil && code >= 200 && code < 400 {
				status = "success"
			} else if errors.As(err, &local) || probeCtx.Err() != nil {
				status = "unknown"
			}
			x := endpointProbeOutcome{endpointProbeResult: endpointProbeResult{Site: i + 1, Status: status, HTTPCode: code, LatencyMS: time.Since(started).Milliseconds()}, err: err}
			if err != nil {
				x.Error = err.Error()
			}
			results <- x
		}()
	}
	var list []endpointProbeResult
	var success bool
	var code int
	var firstErr error
	unknown := false
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			return 0, ctx.Err(), true, list
		case r := <-results:
			list = append(list, r.endpointProbeResult)
			if r.Status == "success" {
				success = true
				code = r.HTTPCode
				if earlySuccess {
					return code, nil, false, list
				}
			}
			if r.Status == "unknown" {
				unknown = true
			}
			if firstErr == nil && r.err != nil {
				firstErr = r.err
			}
		}
	}
	if success {
		return code, nil, false, list
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("ни один из сайтов не вернул успешный HTTP-ответ")
	}
	return 0, firstErr, unknown, list
}
