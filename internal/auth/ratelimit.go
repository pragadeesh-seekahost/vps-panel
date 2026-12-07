package auth

import (
	"math"
	"net/netip"
	"sync"
	"time"
)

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

type Limiter struct {
	mu       sync.Mutex
	capacity float64
	refill   time.Duration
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
