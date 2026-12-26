package mcp

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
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

// address groups IPv6 clients by /64. Only a trusted peer can identify earlier hops.
func address(r *http.Request, trusted ...netip.Prefix) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := remote.Addr().Unmap()
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		if !slices.ContainsFunc(trusted, func(prefix netip.Prefix) bool { return prefix.Contains(ip) }) {
			break
		}
		hop, err := netip.ParseAddr(strings.TrimSpace(forwarded[i]))
		if err != nil || hop.Zone() != "" {
			ip = remote.Addr().Unmap()
			break
		}
		ip = hop.Unmap()
	}
	if ip.Is6() {
		if network, err := ip.Prefix(64); err == nil {
			return network.String()
		}
	}
	return ip.String()
}
