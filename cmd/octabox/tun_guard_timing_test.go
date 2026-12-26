package main

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// Simulate a healthy temporary SOCKS server whose outbound CONNECT stalls.
func TestMonitorStalledOutboundDeadline(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, e := l.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(8 * time.Second))
		b := make([]byte, 3)
		if _, e = io.ReadFull(c, b); e != nil {
			return
		}
		c.Write([]byte{5, 2})
		h := make([]byte, 2)
		if _, e = io.ReadFull(c, h); e != nil {
			return
		}
		n := int(h[1])
		b = make([]byte, n+1)
		if _, e = io.ReadFull(c, b); e != nil {
			return
		}
		b = make([]byte, int(b[n]))
		if _, e = io.ReadFull(c, b); e != nil {
			return
		}
		c.Write([]byte{1, 0})
		b = make([]byte, 4)
		if _, e = io.ReadFull(c, b); e != nil {
			return
		}
		<-time.After(6 * time.Second)
	}()
	start := time.Now()
	_, err = socksHTTPProbe(l.Addr().(*net.TCPAddr).Port, "http://example.org/", 5*time.Second, nil, "u", "p")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("stalled outbound accepted")
	}
	var local *probeLocalError
	if errors.As(err, &local) {
		t.Fatalf("outbound stall classified local: %v", err)
	}
	if elapsed < 4500*time.Millisecond || elapsed > 7*time.Second {
		t.Fatalf("deadline %v", elapsed)
	}
	<-done
}
