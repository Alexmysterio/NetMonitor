package api

import (
	"sync"
	"time"
)

type loginEntry struct {
	failures     int
	first        time.Time
	blockedUntil time.Time
}

// loginGuard limits failed login attempts per client IP. It is intentionally
// in-memory: enough to stop online brute force on a single core, while Redis
// keeps the rest of the distributed state.
type loginGuard struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	entries map[string]*loginEntry
}

func newLoginGuard(max int, window time.Duration) *loginGuard {
	return &loginGuard{max: max, window: window, entries: map[string]*loginEntry{}}
}

func (g *loginGuard) Allowed(key string) (bool, time.Duration) {
	if key == "" {
		return true, 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	e := g.entries[key]
	if e == nil {
		return true, 0
	}
	if e.blockedUntil.After(now) {
		return false, e.blockedUntil.Sub(now)
	}
	if now.Sub(e.first) > g.window {
		delete(g.entries, key)
	}
	return true, 0
}

func (g *loginGuard) Fail(key string) {
	if key == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	e := g.entries[key]
	if e == nil || now.Sub(e.first) > g.window {
		e = &loginEntry{first: now}
		g.entries[key] = e
	}
	e.failures++
	if e.failures >= g.max {
		e.blockedUntil = now.Add(g.window)
	}
	if len(g.entries) > 4096 {
		for k, v := range g.entries {
			if now.Sub(v.first) > g.window && !v.blockedUntil.After(now) {
				delete(g.entries, k)
			}
		}
	}
}

func (g *loginGuard) Success(key string) {
	if key == "" {
		return
	}
	g.mu.Lock()
	delete(g.entries, key)
	g.mu.Unlock()
}

type toolWindow struct {
	start time.Time
	count int
}

type toolLimiter struct {
	mu      sync.Mutex
	entries map[string]*toolWindow
}

func newToolLimiter() *toolLimiter {
	return &toolLimiter{entries: map[string]*toolWindow{}}
}

func (l *toolLimiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	if limit <= 0 || window <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	e := l.entries[key]
	if e == nil || now.Sub(e.start) >= window {
		l.entries[key] = &toolWindow{start: now, count: 1}
		if len(l.entries) > 8192 {
			for k, v := range l.entries {
				if now.Sub(v.start) >= window {
					delete(l.entries, k)
				}
			}
		}
		return true, 0
	}
	if e.count >= limit {
		return false, window - now.Sub(e.start)
	}
	e.count++
	return true, 0
}
