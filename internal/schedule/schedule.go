// Package schedule runs the panel's background work on timers.
package schedule

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Task is work run First after start, then Every after each run ends.
type Task struct {
	Name  string
	First time.Duration
	Every time.Duration
	Run   func(context.Context) error
}

// Run runs each task on its own timer until ctx ends. A failed run is
// logged under the task's name; the task runs again at its next time.
func Run(ctx context.Context, log *slog.Logger, tasks []Task) {
	var wg sync.WaitGroup
	for _, t := range tasks {
		wg.Go(func() { t.loop(ctx, log) })
	}
	wg.Wait()
}

func (t Task) loop(ctx context.Context, log *slog.Logger) {
	timer := time.NewTimer(t.First)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if err := t.Run(ctx); err != nil && ctx.Err() == nil {
			log.Warn(t.Name, "err", err)
		}
		timer.Reset(t.Every)
	}
}

// Retry runs fn until it succeeds, at most tries times, wait apart.
func Retry(ctx context.Context, log *slog.Logger, name string, tries int, wait time.Duration, fn func(context.Context) error) {
	for range tries {
		err := fn(ctx)
		if err == nil || ctx.Err() != nil {
			return
		}
		log.Warn(name+": trying again", "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
