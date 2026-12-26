package main

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// Request bodies must make progress and finish within a bounded time. Uploads
// get their own substantially longer budget; these are not response deadlines.
type bodyDeadlinePolicy struct{ jsonIdle, jsonTotal, uploadIdle, uploadTotal time.Duration }

var standardBodyDeadlines = bodyDeadlinePolicy{jsonIdle: 30 * time.Second, jsonTotal: 60 * time.Second, uploadIdle: 60 * time.Second, uploadTotal: 2 * time.Hour}

type deadlineBody struct {
	io.ReadCloser
	controller *http.ResponseController
	idle       time.Duration
	end        time.Time
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	deadline := time.Now().Add(b.idle)
	if b.end.Before(deadline) {
		deadline = b.end
	}
	if err := b.controller.SetReadDeadline(deadline); err != nil {
		return 0, fmt.Errorf("установка тайм-аута тела: %w", err)
	}
	return b.ReadCloser.Read(p)
}
func withBodyDeadlines(next http.Handler, limits bodyDeadlinePolicy) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Even GET or unknown routes can carry an unread body which net/http drains.
		needs := r.Body != nil && r.Body != http.NoBody
		if !needs {
			next.ServeHTTP(w, r)
			return
		}
		idle, total := limits.jsonIdle, limits.jsonTotal
		if r.Method == http.MethodPost && r.URL.Path == "/api/update/upload" {
			idle, total = limits.uploadIdle, limits.uploadTotal
		}
		if idle <= 0 || total <= 0 {
			http.Error(w, "ошибка настройки тайм-аута тела", http.StatusInternalServerError)
			return
		}
		end := time.Now().Add(total)
		first := time.Now().Add(idle)
		if end.Before(first) {
			first = end
		}
		controller := http.NewResponseController(w)
		// Install before routing: net/http may drain an unread request body itself.
		if err := controller.SetReadDeadline(first); err != nil {
			http.Error(w, "не удалось установить тайм-аут тела запроса", http.StatusInternalServerError)
			return
		}
		// Keep net/http's original request intact: it checks concrete body types
		// to reject Expect: 100-continue and avoid draining oversized bodies.
		wrapped := r.WithContext(r.Context())
		wrapped.Body = &deadlineBody{ReadCloser: r.Body, controller: controller, idle: idle, end: end}
		// Do not clear the deadline here: net/http may still drain an unread body.
		// The HTTP server installs a fresh header deadline for the next request.
		next.ServeHTTP(w, wrapped)
	})
}
