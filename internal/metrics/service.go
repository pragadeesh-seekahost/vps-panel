package metrics

import (
	"context"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
)

const Interval = 10 * time.Second

type Service struct {
	store *Store
	col   *Collector

	mu     sync.RWMutex
	latest Sample
	subs   map[chan Sample]struct{}
}

func NewService(store *Store, col *Collector) *Service {
	col.Collect(time.Now())
	return &Service{store: store, col: col, subs: map[chan Sample]struct{}{}}
}

func (s *Service) Store() *Store { return s.store }

func (s *Service) Latest() Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.latest
}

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

func (s *Service) Tasks() []schedule.Task {
	return []schedule.Task{
		{Name: "store metrics", First: Interval, Every: Interval, Run: func(ctx context.Context) error { return s.Collect(ctx, time.Now()) }},
		{Name: "roll up metrics", First: time.Minute, Every: time.Minute, Run: func(ctx context.Context) error { return s.store.Rollup(ctx, time.Now()) }},
	}
}
