package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"
)

func TestBodyDeadlineIdleAndOverall(t *testing.T) {
	cases := []struct {
		name, method, path string
		idle, total        time.Duration
		trickle            bool
	}{
		{"idle-json", "POST", "/api/login", 120 * time.Millisecond, time.Second, false},
		{"overall-json", "POST", "/api/login", 140 * time.Millisecond, 360 * time.Millisecond, true},
		{"idle-upload", "POST", "/api/update/upload", 120 * time.Millisecond, time.Second, false},
		{"overall-upload", "POST", "/api/update/upload", 140 * time.Millisecond, 360 * time.Millisecond, true},
		{"idle-get", "GET", "/healthz", 120 * time.Millisecond, time.Second, false},
		{"idle-unknown", "POST", "/not-api", 120 * time.Millisecond, time.Second, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := make(chan error, 1)
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, e := io.ReadAll(r.Body)
				result <- e
				w.WriteHeader(204)
			})
			limits := bodyDeadlinePolicy{jsonIdle: tc.idle, jsonTotal: tc.total, uploadIdle: tc.idle, uploadTotal: tc.total}
			server := httptest.NewUnstartedServer(withBodyDeadlines(h, limits))
			server.Config.ReadHeaderTimeout = time.Second
			server.Start()
			defer server.Close()
			c, e := net.Dial("tcp", server.Listener.Addr().String())
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_, e = fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: localhost\r\nContent-Length: 1000\r\nConnection: close\r\n\r\n{", tc.method, tc.path)
			if e != nil {
				t.Fatal(e)
			}
			stop := make(chan struct{})
			if tc.trickle {
				go func() {
					ticker := time.NewTicker(35 * time.Millisecond)
					defer ticker.Stop()
					for {
						select {
						case <-stop:
							return
						case <-ticker.C:
							_, _ = c.Write([]byte(" "))
						}
					}
				}()
			}
			defer close(stop)
			select {
			case e := <-result:
				if e == nil {
					t.Fatal("partial body unexpectedly accepted")
				}
				var ne net.Error
				if !isTimeout(e, &ne) {
					t.Fatalf("expected timeout, got %v", e)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("request did not time out")
			}
		})
	}
}
func isTimeout(err error, out *net.Error) bool {
	for err != nil {
		if e, ok := err.(net.Error); ok && e.Timeout() {
			*out = e
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
func TestBodyDeadlineUploadProgressAndKeepAlive(t *testing.T) {
	limits := bodyDeadlinePolicy{jsonIdle: 130 * time.Millisecond, jsonTotal: 500 * time.Millisecond, uploadIdle: 220 * time.Millisecond, uploadTotal: 2 * time.Second}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.WriteHeader(204)
	})
	server := httptest.NewUnstartedServer(withBodyDeadlines(h, limits))
	server.Config.ReadHeaderTimeout = 2 * time.Second
	server.Start()
	defer server.Close()
	c, e := net.Dial("tcp", server.Listener.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	fmt.Fprint(c, "POST /api/update/upload HTTP/1.1\r\nHost: localhost\r\nContent-Length: 4\r\n\r\nA")
	time.Sleep(160 * time.Millisecond)
	fmt.Fprint(c, "B")
	time.Sleep(160 * time.Millisecond)
	fmt.Fprint(c, "C")
	time.Sleep(160 * time.Millisecond)
	fmt.Fprint(c, "D")
	r, e := http.ReadResponse(bufio.NewReader(c), nil)
	if e != nil || r.StatusCode != 204 {
		t.Fatalf("progressing upload failed: %v %v", r, e)
	}
	r.Body.Close()
	time.Sleep(300 * time.Millisecond) // longer than idle: next header has its own deadline
	fmt.Fprint(c, "POST /api/login HTTP/1.1\r\nHost: localhost\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}")
	r, e = http.ReadResponse(bufio.NewReader(c), nil)
	if e != nil || r.StatusCode != 204 {
		t.Fatalf("keep-alive failed after body deadline: %v %v", r, e)
	}
	r.Body.Close()
}
func TestBodyDeadlinePlainHTTPKeepAlive(t *testing.T) {
	limits := bodyDeadlinePolicy{100 * time.Millisecond, 500 * time.Millisecond, 200 * time.Millisecond, time.Second}
	s := httptest.NewUnstartedServer(withBodyDeadlines(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body); w.WriteHeader(204) }), limits))
	s.Config.ReadHeaderTimeout = time.Second
	s.Start()
	defer s.Close()
	client := s.Client()
	defer client.CloseIdleConnections()
	reused := false
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest("POST", s.URL+"/api/login", strings.NewReader("{}"))
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
			if i == 1 {
				reused = info.Reused
			}
		}}))
		r, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if i == 0 {
			time.Sleep(250 * time.Millisecond)
		}
	}
	if !reused {
		t.Fatal("keep-alive connection was not reused")
	}
}

func TestBodyDeadlineUnreadBodyGetsClosed(t *testing.T) {
	limits := bodyDeadlinePolicy{120 * time.Millisecond, time.Second, 250 * time.Millisecond, time.Second}
	closed := make(chan struct{}, 1)
	server := httptest.NewUnstartedServer(withBodyDeadlines(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), limits))
	server.Config.ReadHeaderTimeout = time.Second
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	server.Start()
	defer server.Close()
	c, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprint(c, "GET /healthz HTTP/1.1\r\nHost: localhost\r\nContent-Length: 1000\r\n\r\n{")
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("unread incomplete body kept connection open")
	}
}

func TestBodyDeadlineExpectContinueRejectedPromptly(t *testing.T) {
	server := httptest.NewServer(withBodyDeadlines(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "denied", 403) }), bodyDeadlinePolicy{time.Second, 2 * time.Second, time.Second, 2 * time.Second}))
	defer server.Close()
	c, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(400 * time.Millisecond))
	fmt.Fprint(c, "POST /api/update/upload HTTP/1.1\r\nHost: localhost\r\nContent-Length: 10000\r\nExpect: 100-continue\r\n\r\n")
	response, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal("rejection was delayed", err)
	}
	defer response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatalf("expected immediate 403, got %d", response.StatusCode)
	}
}
