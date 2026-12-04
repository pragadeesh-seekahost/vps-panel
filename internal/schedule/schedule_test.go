package schedule

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour+time.Second)
		defer cancel()
		var fast, slow atomic.Int32
		Run(ctx, slog.New(slog.DiscardHandler), []Task{
			{Name: "fast", First: time.Minute, Every: 10 * time.Minute, Run: func(context.Context) error { fast.Add(1); return errors.New("failed") }},
			{Name: "slow", First: 0, Every: 2 * time.Hour, Run: func(context.Context) error { slow.Add(1); return nil }},
		})
		if fast.Load() != 6 || slow.Load() != 1 {
			t.Errorf("fast ran %d times, slow %d", fast.Load(), slow.Load())
		}
	})
}

func TestRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		Retry(t.Context(), slog.New(slog.DiscardHandler), "x", 5, time.Second, func(context.Context) error {
			calls++
			if calls < 3 {
				return errors.New("not yet")
			}
			return nil
		})
		if calls != 3 {
			t.Errorf("%d calls", calls)
		}
		calls = 0
		Retry(t.Context(), slog.New(slog.DiscardHandler), "x", 4, time.Second, func(context.Context) error { calls++; return errors.New("never") })
		if calls != 4 {
			t.Errorf("%d calls for 4 tries", calls)
		}
	})
}
