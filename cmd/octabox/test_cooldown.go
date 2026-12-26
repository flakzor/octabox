package main

import (
	"sync"
	"time"
)

const outboundTestCooldown = 0 * time.Second

type testLimiter struct {
	mu      sync.Mutex
	running bool
	until   time.Time
}

func (l *testLimiter) status(now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.statusLocked(now)
}
func (l *testLimiter) statusLocked(now time.Time) (bool, int) {
	remaining := l.until.Sub(now)
	if remaining <= 0 {
		return l.running, 0
	}
	return l.running, int((remaining + time.Second - 1) / time.Second)
}
func (l *testLimiter) start(now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	busy, seconds := l.statusLocked(now)
	if busy || seconds > 0 {
		return false, seconds
	}
	l.running = true
	return true, 0
}
func (l *testLimiter) finish(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running = false
	l.until = now.Add(outboundTestCooldown)
}
