package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRealIPKUploadWithBodyDeadline(t *testing.T) {
	path := os.Getenv("SBX_TEST_RELEASE_IPK")
	if path == "" {
		t.Skip("SBX_TEST_RELEASE_IPK not supplied")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	for _, known := range []bool{true, false} {
		t.Run(map[bool]string{true: "length", false: "chunked"}[known], func(t *testing.T) {
			dir := t.TempDir()
			a := &App{store: NewStore(configDirDefault())}
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.uploadUpdateIn(w, r, dir) })
			policy := bodyDeadlinePolicy{jsonIdle: 100 * time.Millisecond, jsonTotal: 500 * time.Millisecond, uploadIdle: 400 * time.Millisecond, uploadTotal: 25 * time.Second}
			server := httptest.NewServer(withBodyDeadlines(handler, policy))
			defer server.Close()
			pr, pw := io.Pipe()
			writerDone := make(chan error, 1)
			go func() {
				defer pw.Close()
				for off := 0; off < len(data); {
					end := off + (256 << 10)
					if end > len(data) {
						end = len(data)
					}
					if _, e := pw.Write(data[off:end]); e != nil {
						writerDone <- e
						return
					}
					off = end
					time.Sleep(3 * time.Millisecond)
				}
				writerDone <- nil
			}()
			req, _ := http.NewRequest("POST", server.URL+"/api/update/upload", pr)
			if known {
				req.ContentLength = int64(len(data))
			}
			client := server.Client()
			client.Timeout = 30 * time.Second
			r, e := client.Do(req)
			if e != nil {
				pr.Close()
				t.Fatal(e)
			}
			defer r.Body.Close()
			var info updateInfo
			if e = json.NewDecoder(r.Body).Decode(&info); e != nil {
				t.Fatal(e)
			}
			if r.StatusCode != 200 {
				t.Fatalf("upload status %d %+v", r.StatusCode, info)
			}
			if e = <-writerDone; e != nil {
				t.Fatal(e)
			}
			if info.Size != int64(len(data)) || info.SHA256 != hex.EncodeToString(sum[:]) {
				t.Fatalf("size/hash mismatch %+v", info)
			}
			b, e := os.ReadFile(filepath.Join(dir, pendingPackageName()))
			if e != nil || !bytes.Equal(b, data) {
				t.Fatal("stored IPK differs", e)
			}
		})
	}
}
func TestInterruptedUploadReleasesLockAndRemovesPartial(t *testing.T) {
	dir := t.TempDir()
	a := &App{store: NewStore(configDirDefault())}
	done := make(chan int, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &statusWriter{ResponseWriter: w}
		a.uploadUpdateIn(rw, r, dir)
		done <- rw.status
	})
	server := httptest.NewServer(withBodyDeadlines(handler, bodyDeadlinePolicy{100 * time.Millisecond, time.Second, 180 * time.Millisecond, time.Second}))
	defer server.Close()
	c, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprint(c, "POST /api/update/upload HTTP/1.1\r\nHost: localhost\r\nContent-Length: 10000\r\n\r\npartial")
	select {
	case s := <-done:
		if s != 400 {
			t.Fatal("expected upload failure", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("upload did not time out")
	}
	files, err := filepath.Glob(filepath.Join(dir, "upload-*.tmp"))
	if err != nil || len(files) != 0 {
		t.Fatal("temporary upload remains", files, err)
	}
	lock, err := updateLock(dir)
	if err != nil {
		t.Fatal("upload lock not released", err)
	}
	lock.Close()
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
