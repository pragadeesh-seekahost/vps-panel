package metrics

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
)

// Interval is how often a sample is collected.
const Interval = 10 * time.Second

// Service runs the collector, stores samples and fans them out to live
// subscribers (the SSE stream and the alert engine).
type Service struct {
	store *Store
	col   *Collector
	log   *slog.Logger

	mu     sync.RWMutex
	latest Sample
	subs   map[chan Sample]struct{}
}

func NewService(store *Store, col *Collector, log *slog.Logger) *Service {
	col.Collect(time.Now()) // primes the counters, so the first stored sample has rates
	return &Service{store: store, col: col, log: log, subs: map[chan Sample]struct{}{}}
}

func (s *Service) Store() *Store { return s.store }

// Latest returns the most recent sample (zero before the first collection).
func (s *Service) Latest() Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.latest
}

// Subscribe returns a channel that receives every new sample. Slow
// subscribers miss samples rather than block collection.
func (s *Service) Subscribe() (<-chan Sample, func()) {
	ch := make(chan Sample, 4)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
}

// Collect takes, publishes and stores one sample.
func (s *Service) Collect(ctx context.Context, now time.Time) error {
	smp := s.col.Collect(now)
	s.mu.Lock()
	s.latest = smp
	for ch := range s.subs {
		select {
		case ch <- smp:
		default:
		}
	}
	s.mu.Unlock()
	return s.store.Write(ctx, smp)
}

// Tasks collect a sample every Interval and roll history up every minute.
func (s *Service) Tasks() []schedule.Task {
	return []schedule.Task{
		{Name: "store metrics", First: Interval, Every: Interval, Run: func(ctx context.Context) error { return s.Collect(ctx, time.Now()) }},
		{Name: "roll up metrics", First: time.Minute, Every: time.Minute, Run: func(ctx context.Context) error { return s.store.Rollup(ctx, time.Now()) }},
	}
}
