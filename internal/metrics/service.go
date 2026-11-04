package metrics

import (
	"context"
	"log/slog"
	"sync"
	"time"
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

// Collect takes and publishes one sample now (used by Run and by tests).
func (s *Service) Collect(ctx context.Context, now time.Time) { s.tick(ctx, now) }

func (s *Service) tick(ctx context.Context, now time.Time) {
	smp := s.col.Collect(now)
	if err := s.store.Write(ctx, smp); err != nil {
		s.log.Warn("store metrics", "err", err)
	}
	s.mu.Lock()
	s.latest = smp
	for ch := range s.subs {
		select {
		case ch <- smp:
		default:
		}
	}
	s.mu.Unlock()
}

// Run collects every Interval and rolls history up every minute until ctx ends.
func (s *Service) Run(ctx context.Context) {
	s.col.Collect(time.Now()) // prime counters so the first stored sample has rates
	t := time.NewTicker(Interval)
	defer t.Stop()
	lastRollup := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.tick(ctx, now)
			if now.Sub(lastRollup) >= time.Minute {
				lastRollup = now
				if err := s.store.Rollup(ctx, now); err != nil {
					s.log.Warn("roll up metrics", "err", err)
				}
			}
		}
	}
}
