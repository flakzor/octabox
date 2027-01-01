package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBodyDeadlineActualRoutes(t *testing.T) {
	a := &App{store: NewStore(t.TempDir())}
	h := withBodyDeadlines(a.lanOnly("", a.routes()), bodyDeadlinePolicy{120 * time.Millisecond, time.Second, 180 * time.Millisecond, time.Second})
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadHeaderTimeout = time.Second
	srv.Start()
	defer srv.Close()
	for _, tc := range []struct {
		name, path, headers string
		want                int
	}{
		{"login", "/api/login", "Content-Type: application/json\r\n", 400},
		{"unauthorized-upload", "/api/update/upload", "Content-Type: application/octet-stream\r\nExpect: 100-continue\r\n", 401},
		{"bad-content-type", "/api/login", "Content-Type: text/plain\r\nExpect: 100-continue\r\n", 415},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: localhost\r\n%sContent-Length: 500\r\n\r\n", tc.path, tc.headers)
			if tc.name == "login" {
				fmt.Fprint(c, "{")
			}
			r, err := http.ReadResponse(bufio.NewReader(c), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			if r.StatusCode != tc.want {
				t.Fatalf("got %v want %d", r.Status, tc.want)
			}
			_, _ = io.Copy(io.Discard, r.Body)
		})
	}
	r, err := srv.Client().Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal(r.Status)
	}
}
