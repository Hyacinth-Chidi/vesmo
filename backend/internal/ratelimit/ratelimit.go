// Package ratelimit keeps per-key token buckets (e.g. per client IP) in memory.
package ratelimit

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	idleTTL    = 10 * time.Minute
	sweepEvery = time.Minute
)

type entry struct {
	lim  *rate.Limiter
	seen time.Time
}

// Limiter allows a burst per key, refilling one token every `per`.
type Limiter struct {
	per   time.Duration
	burst int
	now   func() time.Time

	mu        sync.Mutex
	m         map[string]*entry
	lastSweep time.Time
}

// New returns a limiter with the given refill interval and burst.
func New(per time.Duration, burst int) *Limiter {
	return &Limiter{per: per, burst: burst, now: time.Now, m: map[string]*entry{}}
}

// Allow reports whether one more event for key is allowed now.
func (l *Limiter) Allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= sweepEvery {
		for k, e := range l.m {
			if now.Sub(e.seen) >= idleTTL {
				delete(l.m, k)
			}
		}
		l.lastSweep = now
	}
	e, ok := l.m[key]
	if !ok {
		e = &entry{lim: rate.NewLimiter(rate.Every(l.per), l.burst)}
		l.m[key] = e
	}
	e.seen = now
	return e.lim.AllowN(now, 1)
}

// ClientIP returns the caller's IP. X-Real-IP is trusted only when the direct
// peer is loopback (nginx on the same host sets it).
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if real := net.ParseIP(r.Header.Get("X-Real-IP")); real != nil {
			return real.String()
		}
	}
	return host
}
