package mcp

import (
	"crypto/sha256"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	limitWindow       = time.Minute
	callsPerWindow    = 60
	requestsPerWindow = 120
	wrongPerWindow    = 10
	// maxCounted bounds the memory. Only a flood from many addresses reaches it.
	maxCounted = 10000
	// provenFor is how long a token that worked is let through although others at the
	// same address fail.
	provenFor = 24 * time.Hour
)

// A limiter counts per key and minute. One process serves everything, so the counts are
// in memory.
type limiter struct {
	max    int
	mu     sync.Mutex
	counts map[string]*count
}

type count struct {
	start time.Time
	n     int
}

func newLimiter(perWindow int) *limiter {
	return &limiter{max: perWindow, counts: map[string]*count{}}
}

// add counts one more and returns how many there are now.
func (l *limiter) add(key string, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.current(key, now)
	if current == nil {
		if len(l.counts) >= maxCounted {
			l.clean(now)
		}
		current = &count{start: now}
		l.counts[key] = current
	}
	current.n++
	return current.n
}

// full reports whether one more would be too many.
func (l *limiter) full(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.current(key, now)
	return current != nil && current.n >= l.max
}

func (l *limiter) current(key string, now time.Time) *count {
	if found := l.counts[key]; found != nil && now.Sub(found.start) < limitWindow {
		return found
	}
	return nil
}

func (l *limiter) clean(now time.Time) {
	for key := range l.counts {
		if l.current(key, now) == nil {
			delete(l.counts, key)
		}
	}
	if len(l.counts) >= maxCounted {
		clear(l.counts)
	}
}

// proven remembers the tokens that worked, by hash. There are only as many as users have
// active tokens, and old ones go when a new one comes.
type proven struct {
	mu   sync.Mutex
	last map[[sha256.Size]byte]time.Time
}

func (p *proven) add(hash [sha256.Size]byte, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, known := p.last[hash]; !known {
		for other, at := range p.last {
			if now.Sub(at) >= provenFor {
				delete(p.last, other)
			}
		}
	}
	p.last[hash] = now
}

func (p *proven) has(hash [sha256.Size]byte, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	at, known := p.last[hash]
	return known && now.Sub(at) < provenFor
}

// address returns what counts as one sender. Headers such as X-Forwarded-For are
// ignored, because anybody can write them. One household has a whole /64 of IPv6.
func address(r *http.Request) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := remote.Addr().Unmap()
	if ip.Is6() {
		if network, err := ip.Prefix(64); err == nil {
			return network.String()
		}
	}
	return ip.String()
}
