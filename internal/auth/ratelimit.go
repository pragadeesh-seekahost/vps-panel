package auth

import (
	"math"
	"net/netip"
	"sync"
	"time"
)

// limiterKey groups IPv6 clients by /64, the block one customer usually
// controls, so rotating addresses inside it does not reset the limit.
func limiterKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Is4() || addr.Is4In6() {
		return ip
	}
	p, err := addr.Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// Limiter is an in-memory token bucket per key (for example "login:203.0.113.9").
type Limiter struct {
	mu       sync.Mutex
	capacity float64
	refill   time.Duration // time to regain one token
	buckets  map[string]*bucket
	now      func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewLimiter(capacity int, refill time.Duration) *Limiter {
	return &Limiter{capacity: float64(capacity), refill: refill, buckets: map[string]*bucket{}, now: time.Now}
}

// Allow takes a token for key. When none is left it returns false and how
// long until the next one.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.capacity, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.capacity, b.tokens+float64(now.Sub(b.last))/float64(l.refill))
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) * float64(l.refill))
	return false, wait
}

// Prune drops buckets that have refilled completely, bounding memory.
func (l *Limiter) Prune() {
	l.mu.Lock()
	defer l.mu.Unlock()
	full := time.Duration(l.capacity * float64(l.refill))
	for k, b := range l.buckets {
		if l.now().Sub(b.last) > full {
			delete(l.buckets, k)
		}
	}
}
