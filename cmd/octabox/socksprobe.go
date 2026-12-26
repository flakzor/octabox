package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// probeLocalError reports a failure before the temporary SOCKS listener has
// accepted CONNECT. Such errors do not establish that the outbound is down.
type probeLocalError struct{ err error }

func (e *probeLocalError) Error() string { return e.err.Error() }
func (e *probeLocalError) Unwrap() error { return e.err }
func localProbeError(err error) error {
	if err == nil {
		return nil
	}
	return &probeLocalError{err: err}
}

func socksHTTPProbe(port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string) (int, error) {
	return socksHTTPProbeContext(context.Background(), port, target, timeout, rootCAs, username, password)
}
func socksHTTPProbeContext(ctx context.Context, port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string) (int, error) {
	if err := validateTestURL(target); err != nil {
		return 0, localProbeError(err)
	}
	u, err := url.Parse(target)
	if err != nil {
		return 0, localProbeError(err)
	}
	host := u.Hostname()
	hostPort := u.Port()
	if hostPort == "" {
		if u.Scheme == "http" {
			hostPort = "80"
		} else {
			hostPort = "443"
		}
	}
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return 0, localProbeError(err)
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte{0x05, 0x01, 0x02}); err != nil {
		return 0, localProbeError(err)
	}
	greet := make([]byte, 2)
	if _, err := io.ReadFull(conn, greet); err != nil {
		return 0, localProbeError(err)
	}
	if greet[0] != 0x05 || greet[1] != 0x02 {
		return 0, localProbeError(fmt.Errorf("SOCKS5 auth negotiation failed"))
	}
	if len(username) > 255 || len(password) > 255 {
		return 0, localProbeError(fmt.Errorf("SOCKS5 credentials too long"))
	}
	auth := []byte{1, byte(len(username))}
	auth = append(auth, username...)
	auth = append(auth, byte(len(password)))
	auth = append(auth, password...)
	if _, err = conn.Write(auth); err != nil {
		return 0, localProbeError(err)
	}
	replyAuth := make([]byte, 2)
	if _, err = io.ReadFull(conn, replyAuth); err != nil {
		return 0, localProbeError(err)
	}
	if replyAuth[0] != 1 || replyAuth[1] != 0 {
		return 0, localProbeError(fmt.Errorf("SOCKS5 authentication failed"))
	}
	portNum, _ := strconv.Atoi(hostPort)
	request := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			request = append(request, 0x01)
			request = append(request, v4...)
		} else {
			request = append(request, 0x04)
			request = append(request, ip.To16()...)
		}
	} else {
		request = append(request, 0x03, byte(len(host)))
		request = append(request, host...)
	}
	request = append(request, byte(portNum>>8), byte(portNum))
	if _, err := conn.Write(request); err != nil {
		return 0, err
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return 0, err
	}
	if reply[1] != 0x00 {
		return 0, fmt.Errorf("SOCKS5 CONNECT failed, reply code %d", reply[1])
	}
	switch reply[3] {
	case 0x01:
		_, err = io.CopyN(io.Discard, conn, 4+2)
	case 0x04:
		_, err = io.CopyN(io.Discard, conn, 16+2)
	case 0x03:
		var l [1]byte
		if _, err = io.ReadFull(conn, l[:]); err == nil {
			_, err = io.CopyN(io.Discard, conn, int64(l[0])+2)
		}
	}
	if err != nil {
		return 0, err
	}
	var reader io.Reader = conn
	var writer io.Writer = conn
	if u.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: rootCAs, NextProtos: []string{"http/1.1"}})
		if err := tlsConn.Handshake(); err != nil {
			return 0, err
		}
		defer tlsConn.Close()
		reader = tlsConn
		writer = tlsConn
	}
	path := u.RequestURI()
	req := "GET " + path + " HTTP/1.1\r\nHost: " + u.Host + "\r\nUser-Agent: octabox-probe\r\nConnection: close\r\n\r\n"
	if _, err := writer.Write([]byte(req)); err != nil {
		return 0, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(reader), &http.Request{Method: "GET"})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 512)
	return resp.StatusCode, nil
}

const speedTestBytes int64 = 5000000
const speedTestLimit int64 = 500000000
const speedTestDuration = 30 * time.Second
const speedTestStreams = 10
const speedStreamBytes int64 = speedTestLimit / speedTestStreams

type speedServer struct {
	name, target string
	ranged       bool
	streaming    bool
}

func lookupSpeedServer(id string) (speedServer, bool) {
	switch id {
	case "", "libre-ams":
		return speedServer{"LibreSpeed (Амстердам)", "https://ams.speedtest.clouvider.net/backend/garbage.php?ckSize=48", false, true}, true
	case "libre-lon":
		return speedServer{"LibreSpeed (Лондон)", "https://lon.speedtest.clouvider.net/backend/garbage.php?ckSize=48", false, true}, true
	case "libre-fra":
		return speedServer{"LibreSpeed (Франкфурт)", "https://fra.speedtest.clouvider.net/backend/garbage.php?ckSize=48", false, true}, true
	case "libre-prg":
		return speedServer{"LibreSpeed (Прага)", "https://speedtest.cesnet.cz/backend/garbage.php?ckSize=48", false, true}, true
	case "libre-beg":
		return speedServer{"LibreSpeed (Белград)", "https://speedtest1.sox.rs/librespeed/backend/garbage.php?ckSize=48", false, true}, true
	case "truefilesize":
		return speedServer{"TrueFileSize", "https://cdn.truefilesize.com/test/test-100mb.bin", true, false}, true
	default:
		return speedServer{}, false
	}
}

func socksDownloadProbe(ctx context.Context, port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string) (int, int64, time.Duration, error) {
	return socksDownloadSized(ctx, port, target, timeout, rootCAs, username, password, speedTestBytes)
}

func socksDownloadSized(ctx context.Context, port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string, expected int64) (int, int64, time.Duration, error) {
	return socksDownloadConfigured(ctx, port, target, timeout, rootCAs, username, password, expected, false)
}
func socksDownloadConfigured(ctx context.Context, port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string, expected int64, ranged bool) (int, int64, time.Duration, error) {
	return socksDownloadOptions(ctx, port, target, timeout, rootCAs, username, password, expected, ranged, false)
}
func socksDownloadOptions(ctx context.Context, port int, target string, timeout time.Duration, rootCAs *x509.CertPool, username, password string, expected int64, ranged, streaming bool) (int, int64, time.Duration, error) {
	if err := validateTestURL(target); err != nil {
		return 0, 0, 0, err
	}
	u, err := url.Parse(target)
	if err != nil {
		return 0, 0, 0, err
	}
	host := u.Hostname()
	hostPort := u.Port()
	if hostPort == "" {
		if u.Scheme == "http" {
			hostPort = "80"
		} else {
			hostPort = "443"
		}
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), timeout)
	if err != nil {
		return 0, 0, 0, err
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte{0x05, 0x01, 0x02}); err != nil {
		return 0, 0, 0, err
	}
	greet := make([]byte, 2)
	if _, err := io.ReadFull(conn, greet); err != nil {
		return 0, 0, 0, err
	}
	if greet[0] != 0x05 || greet[1] != 0x02 {
		return 0, 0, 0, fmt.Errorf("SOCKS5 auth negotiation failed")
	}
	if len(username) > 255 || len(password) > 255 {
		return 0, 0, 0, fmt.Errorf("SOCKS5 credentials too long")
	}
	auth := []byte{1, byte(len(username))}
	auth = append(auth, username...)
	auth = append(auth, byte(len(password)))
	auth = append(auth, password...)
	if _, err = conn.Write(auth); err != nil {
		return 0, 0, 0, err
	}
	replyAuth := make([]byte, 2)
	if _, err = io.ReadFull(conn, replyAuth); err != nil {
		return 0, 0, 0, err
	}
	if replyAuth[0] != 1 || replyAuth[1] != 0 {
		return 0, 0, 0, fmt.Errorf("SOCKS5 authentication failed")
	}
	portNum, _ := strconv.Atoi(hostPort)
	request := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			request = append(request, 0x01)
			request = append(request, v4...)
		} else {
			request = append(request, 0x04)
			request = append(request, ip.To16()...)
		}
	} else {
		request = append(request, 0x03, byte(len(host)))
		request = append(request, host...)
	}
	request = append(request, byte(portNum>>8), byte(portNum))
	if _, err := conn.Write(request); err != nil {
		return 0, 0, 0, err
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return 0, 0, 0, err
	}
	if reply[1] != 0x00 {
		return 0, 0, 0, fmt.Errorf("SOCKS5 CONNECT failed, reply code %d", reply[1])
	}
	switch reply[3] {
	case 0x01:
		_, err = io.CopyN(io.Discard, conn, 4+2)
	case 0x04:
		_, err = io.CopyN(io.Discard, conn, 16+2)
	case 0x03:
		var l [1]byte
		if _, err = io.ReadFull(conn, l[:]); err == nil {
			_, err = io.CopyN(io.Discard, conn, int64(l[0])+2)
		}
	}
	if err != nil {
		return 0, 0, 0, err
	}
	var reader io.Reader = conn
	var writer io.Writer = conn
	if u.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: rootCAs, NextProtos: []string{"http/1.1"}})
		if err := tlsConn.Handshake(); err != nil {
			return 0, 0, 0, err
		}
		defer tlsConn.Close()
		reader = tlsConn
		writer = tlsConn
	}
	path := u.RequestURI()
	req := "GET " + path + " HTTP/1.1\r\nHost: " + u.Host + "\r\nUser-Agent: octabox-probe\r\nAccept-Encoding: identity\r\nConnection: close\r\n\r\n"
	if ranged {
		req = strings.Replace(req, "Connection: close\r\n", fmt.Sprintf("Range: bytes=0-%d\r\nConnection: close\r\n", expected-1), 1)
	}
	if _, err := writer.Write([]byte(req)); err != nil {
		return 0, 0, 0, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(reader), &http.Request{Method: "GET"})
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() { _ = conn.Close(); _ = resp.Body.Close() }()
	wantedStatus := http.StatusOK
	if ranged {
		wantedStatus = http.StatusPartialContent
	}
	if resp.StatusCode != wantedStatus {
		return resp.StatusCode, 0, 0, fmt.Errorf("сервер скорости ответил HTTP %d", resp.StatusCode)
	}
	if ranged {
		prefix := fmt.Sprintf("bytes 0-%d/", expected-1)
		cr := resp.Header.Get("Content-Range")
		if !strings.HasPrefix(cr, prefix) {
			return resp.StatusCode, 0, 0, fmt.Errorf("сервер вернул некорректный диапазон данных")
		}
		size, parseErr := strconv.ParseInt(strings.TrimPrefix(cr, prefix), 10, 64)
		if parseErr != nil || size < expected {
			return resp.StatusCode, 0, 0, fmt.Errorf("сервер вернул некорректный диапазон данных")
		}
	}
	if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "application/octet-stream") || (resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity") {
		return resp.StatusCode, 0, 0, fmt.Errorf("сервер вернул неподходящий тип данных")
	}
	if (!streaming && resp.ContentLength != expected) || (streaming && resp.ContentLength >= 0 && (resp.ContentLength < expected || resp.ContentLength > 50331648)) {
		return resp.StatusCode, 0, 0, fmt.Errorf("сервер вернул неожиданный размер данных")
	}
	started := time.Now()
	sink := io.Writer(io.Discard)
	if counter, ok := ctx.Value(speedCounterKey{}).(*speedByteCounter); ok && counter != nil {
		sink = counter
	}
	n, readErr := io.CopyN(sink, resp.Body, expected)
	if streaming {
		_ = conn.Close()
	}
	elapsed := time.Since(started)
	if readErr != nil {
		if timeoutErr, ok := readErr.(net.Error); ok && timeoutErr.Timeout() && ctx.Err() == nil && n >= 250000 {
			return resp.StatusCode, n, elapsed, nil
		}
		return resp.StatusCode, n, elapsed, fmt.Errorf("загрузка прервана: %w", readErr)
	}
	return resp.StatusCode, n, elapsed, nil
}

// Sequential capped requests. The
// timer includes connection setup and gaps between chunks, not just body reads.
func speedDownloadSeries(parent context.Context, maxBytes int64, limit time.Duration, probe func(context.Context) (int, int64, error)) (int, int64, time.Duration, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	started := time.Now()
	var total int64
	var code int
	for total < maxBytes {
		if err := ctx.Err(); err != nil {
			if parent.Err() == nil && err == context.DeadlineExceeded && total >= 250000 {
				return code, total, time.Since(started), nil
			}
			return code, total, time.Since(started), err
		}
		status, n, err := probe(ctx)
		if n < 0 || n > speedTestBytes || n > maxBytes-total {
			return status, total, time.Since(started), fmt.Errorf("некорректный размер тестовых данных")
		}
		total += n
		code = status
		if err != nil {
			if parent.Err() == nil && ctx.Err() == context.DeadlineExceeded && total >= 250000 {
				return code, total, time.Since(started), nil
			}
			return code, total, time.Since(started), err
		}
		if n != speedTestBytes {
			// A partial response is usable only when the deadline has expired.
			if parent.Err() == nil && ctx.Err() == context.DeadlineExceeded && total >= 250000 {
				return code, total, time.Since(started), nil
			}
			return code, total, time.Since(started), fmt.Errorf("тестовая загрузка прервана")
		}
	}
	return code, total, time.Since(started), nil
}

// Ten fixed-size downloads bound aggregate body data to 500 MB. Results are
// measured over common wall time, including SOCKS/TLS setup and slow streams.
func speedDownloadParallel(parent context.Context, limit time.Duration, probe func(context.Context) (int, int64, error)) (int, int64, time.Duration, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	started := time.Now()
	type item struct {
		status int
		n      int64
		err    error
	}
	ch := make(chan item, speedTestStreams)
	for i := 0; i < speedTestStreams; i++ {
		go func() { status, n, err := probe(ctx); ch <- item{status, n, err} }()
	}
	var total int64
	code := 0
	var firstErr error
	for i := 0; i < speedTestStreams; i++ {
		r := <-ch
		if r.n < 0 || r.n > speedStreamBytes {
			if firstErr == nil {
				firstErr = fmt.Errorf("некорректный размер тестовых данных")
				cancel()
			}
			continue
		}
		total += r.n
		if r.status == 200 {
			code = 200
		} else if code == 0 {
			code = r.status
		}
		if r.err != nil && ctx.Err() == nil && firstErr == nil {
			firstErr = r.err
			cancel()
		}
		if r.err == nil && r.n != speedStreamBytes && ctx.Err() == nil && firstErr == nil {
			firstErr = fmt.Errorf("тестовая загрузка прервана")
			cancel()
		}
	}
	duration := time.Since(started)
	if parent.Err() != nil {
		return code, total, duration, parent.Err()
	}
	if firstErr != nil {
		return code, total, duration, firstErr
	}
	if ctx.Err() == context.DeadlineExceeded && total >= 250000 {
		return code, total, duration, nil
	}
	if ctx.Err() != nil {
		return code, total, duration, ctx.Err()
	}
	if total != speedTestLimit {
		return code, total, duration, fmt.Errorf("тестовая загрузка прервана")
	}
	return code, total, duration, nil
}

// Up to ten 50 MB transfers share a worker pool; total remains capped at 500 MB.
func speedDownloadWorkers(parent context.Context, limit time.Duration, streams int, probe func(context.Context) (int, int64, error)) (int, int64, time.Duration, error) {
	if streams != 5 && streams != 8 && streams != 10 {
		return 0, 0, 0, fmt.Errorf("недопустимое число потоков")
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	started := time.Now()
	type item struct {
		code int
		n    int64
		err  error
		ack  chan struct{}
		done bool
	}
	tasks := make(chan struct{}, 10)
	for i := 0; i < 10; i++ {
		tasks <- struct{}{}
	}
	close(tasks)
	ch := make(chan item)
	for i := 0; i < streams; i++ {
		go func() {
			defer func() { ch <- item{done: true} }()
			for range tasks {
				if ctx.Err() != nil {
					return
				}
				code, n, err := probe(ctx)
				ack := make(chan struct{})
				ch <- item{code: code, n: n, err: err, ack: ack}
				<-ack
				if ctx.Err() != nil {
					return
				}
			}
		}()
	}
	var total int64
	code := 0
	var firstErr error
	for done := 0; done < streams; {
		r := <-ch
		if r.done {
			done++
			continue
		}
		if r.n < 0 || r.n > speedStreamBytes {
			if firstErr == nil {
				firstErr = fmt.Errorf("некорректный размер тестовых данных")
				cancel()
			}
		} else {
			total += r.n
			if r.code == 200 {
				code = 200
			} else if code == 0 {
				code = r.code
			}
			if r.err != nil && ctx.Err() == nil && firstErr == nil {
				firstErr = r.err
				cancel()
			}
			if r.err == nil && r.n != speedStreamBytes && ctx.Err() == nil && firstErr == nil {
				firstErr = fmt.Errorf("тестовая загрузка прервана")
				cancel()
			}
		}
		close(r.ack)
	}
	d := time.Since(started)
	if parent.Err() != nil {
		return code, total, d, parent.Err()
	}
	if firstErr != nil {
		return code, total, d, firstErr
	}
	if ctx.Err() == context.DeadlineExceeded && total >= 250000 {
		return code, total, d, nil
	}
	if ctx.Err() != nil {
		return code, total, d, ctx.Err()
	}
	if total != speedTestLimit {
		return code, total, d, fmt.Errorf("тестовая загрузка прервана")
	}
	return code, total, d, nil
}

// Distribute an approved byte budget across the selected number of workers.
func speedDownloadBudget(parent context.Context, limit time.Duration, streams int, budget int64, probe func(context.Context, int64) (int, int64, error)) (int, int64, time.Duration, error) {
	if streams != 1 && streams != 5 && streams != 10 {
		return 0, 0, 0, fmt.Errorf("недопустимое число потоков")
	}
	if budget != 100000000 && budget != 300000000 && budget != 500000000 {
		return 0, 0, 0, fmt.Errorf("недопустимый лимит данных")
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	started := time.Now()
	type item struct {
		code     int
		n        int64
		expected int64
		err      error
		ack      chan struct{}
		done     bool
	}
	size := budget / int64(streams)
	if size > speedStreamBytes {
		size = speedStreamBytes
	}
	tasks := make(chan int64, 20)
	for remaining := budget; remaining > 0; {
		part := size
		if part > remaining {
			part = remaining
		}
		tasks <- part
		remaining -= part
	}
	close(tasks)
	ch := make(chan item)
	for i := 0; i < streams; i++ {
		go func() {
			defer func() { ch <- item{done: true} }()
			for expected := range tasks {
				if ctx.Err() != nil {
					return
				}
				code, n, err := probe(ctx, expected)
				ack := make(chan struct{})
				ch <- item{code: code, n: n, expected: expected, err: err, ack: ack}
				<-ack
				if ctx.Err() != nil {
					return
				}
			}
		}()
	}
	var total int64
	code := 0
	var firstErr error
	for done := 0; done < streams; {
		r := <-ch
		if r.done {
			done++
			continue
		}
		if r.n < 0 || r.n > r.expected {
			if firstErr == nil {
				firstErr = fmt.Errorf("некорректный размер тестовых данных")
				cancel()
			}
		} else {
			total += r.n
			if r.code == 200 {
				code = 200
			} else if code == 0 {
				code = r.code
			}
			if r.err != nil && ctx.Err() == nil && firstErr == nil {
				firstErr = r.err
				cancel()
			}
			if r.err == nil && r.n != r.expected && ctx.Err() == nil && firstErr == nil {
				firstErr = fmt.Errorf("тестовая загрузка прервана")
				cancel()
			}
		}
		close(r.ack)
	}
	d := time.Since(started)
	if parent.Err() != nil {
		return code, total, d, parent.Err()
	}
	if firstErr != nil {
		return code, total, d, firstErr
	}
	if ctx.Err() == context.DeadlineExceeded && total >= 250000 {
		return code, total, d, nil
	}
	if ctx.Err() != nil {
		return code, total, d, ctx.Err()
	}
	if total != budget {
		return code, total, d, fmt.Errorf("тестовая загрузка прервана")
	}
	return code, total, d, nil
}
