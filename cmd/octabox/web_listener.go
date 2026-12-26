package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
)

// webListener changes the HTTP listener without restarting the core. The new
// address must bind successfully before the old one is released.
type webListener struct {
	mu         sync.Mutex
	server     *http.Server
	current    net.Listener
	overridden bool
}

func (w *webListener) reserve(addr string) (net.Listener, error) {
	if w.overridden {
		return nil, fmt.Errorf("адрес задан параметром -listen; измените параметр запуска службы")
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть новый адрес панели: %v. Старый адрес сохранён. Если используется тот же порт, сначала выберите другой порт", err)
	}
	return l, nil
}

func (w *webListener) activate(l net.Listener) {
	w.mu.Lock()
	previous := w.current
	w.current = l
	go func() {
		if err := w.server.Serve(l); err != nil && err != http.ErrServerClosed {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("веб-интерфейс: %v", err)
			}
		}
	}()
	if previous != nil {
		_ = previous.Close()
	}
	w.mu.Unlock()
}
