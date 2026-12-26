package main

import (
	"context"
	"sync/atomic"
	"time"
)

// speedByteCounter counts only application payload consumed by the probe.
type speedByteCounter struct{ total atomic.Int64 }

func (c *speedByteCounter) Write(p []byte) (int, error) {
	c.total.Add(int64(len(p)))
	return len(p), nil
}

type speedCounterKey struct{}

// speedPeakSampler reports the highest full, non-overlapping measurement
// interval; incomplete trailing intervals are intentionally excluded.
type speedPeakSampler struct {
	at      time.Time
	bytes   int64
	peak    float64
	samples int
}

func (s *speedPeakSampler) sample(at time.Time, count int64, interval time.Duration) {
	elapsed := at.Sub(s.at)
	if elapsed < interval || count < s.bytes {
		return
	}
	delta := count - s.bytes
	if delta == 0 {
		s.at = at
		s.bytes = count
		return
	}
	mbps := float64(delta) * 8 / elapsed.Seconds() / 1000000
	if mbps > s.peak {
		s.peak = mbps
	}
	s.samples++
	s.at = at
	s.bytes = count
}
func startSpeedMeter(parent context.Context, interval time.Duration) (context.Context, func() (float64, bool)) {
	counter := &speedByteCounter{}
	started := time.Now()
	stop := make(chan struct{})
	done := make(chan speedPeakSampler, 1)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		sampler := speedPeakSampler{at: started}
		for {
			select {
			case <-ticker.C:
				sampler.sample(time.Now(), counter.total.Load(), interval)
			case <-stop:
				done <- sampler
				return
			}
		}
	}()
	return context.WithValue(parent, speedCounterKey{}, counter), func() (float64, bool) { close(stop); s := <-done; return s.peak, s.samples > 0 }
}
