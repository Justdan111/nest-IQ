package web

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Limiter allows a number of attempts per key in each window of time. It lives
// in memory, which is enough for one server.
type Limiter struct {
	limit  int
	window time.Duration

	mu        sync.Mutex // guards everything below
	windows   map[string]attempts
	nextSweep time.Time
}

type attempts struct {
	count int
	until time.Time
}

func NewLimiter(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, windows: make(map[string]attempts)}
}

// Allow records an attempt. When it returns false, wait says for how long.
func (l *Limiter) Allow(key string) (ok bool, wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if !now.Before(l.nextSweep) {
		// Forget finished windows, so the map cannot grow for ever.
		for k, a := range l.windows {
			if !now.Before(a.until) {
				delete(l.windows, k)
			}
		}
		l.nextSweep = now.Add(l.window)
	}

	a := l.windows[key]
	if !now.Before(a.until) {
		a = attempts{until: now.Add(l.window)}
	}
	if a.count >= l.limit {
		return false, a.until.Sub(now)
	}
	a.count++
	l.windows[key] = a
	return true, 0
}

// Reset forgets a key, for example after a successful sign-in.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.windows, key)
}

func TooManyRequests(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	Error(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Please wait and try again.")
}

// ClientIP is the address of the direct caller. Behind a hosting proxy that is
// the proxy itself, so this must change before the API is deployed.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
