package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

func newRunner(t *testing.T) *Runner {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewRunner(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestJobSucceedsWithLog(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	release := make(chan struct{})
	var doneErr error = errors.New("unset")
	j, err := r.Submit(ctx, "test", "site:a", "Test job", 0, []Step{
		{"First", func(_ context.Context, p *Progress) error { p.Logf("hello"); return nil }},
		{"Second", func(context.Context, *Progress) error { <-release; return nil }},
	}, func(_ context.Context, err error) { doneErr = err })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Submit(ctx, "test", "site:a", "Again", 0, nil, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("second job on the same target: %v", err)
	}
	if _, err := r.Submit(ctx, "test", "site:b", "Other target", 0, nil, nil); err != nil {
		t.Fatalf("other target blocked: %v", err)
	}
	close(release)
	r.Wait()
	got, err := r.Get(ctx, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != StateSucceeded || got.Step != 1 || !strings.Contains(got.Log, "hello") || !strings.Contains(got.Log, "▸ Second") || doneErr != nil {
		t.Fatalf("job %+v (done err %v)", got, doneErr)
	}
	if r.Busy("site:a") {
		t.Fatal("target still locked")
	}
}

func TestJobFailureAndPanic(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	j1, _ := r.Submit(ctx, "test", "x", "Fails", 0, []Step{
		{"Break", func(context.Context, *Progress) error { return errors.New("nginx -t failed") }},
		{"Never", func(context.Context, *Progress) error { t.Error("ran after failure"); return nil }},
	}, nil)
	j2, _ := r.Submit(ctx, "test", "y", "Panics", 0, []Step{
		{"Boom", func(context.Context, *Progress) error { panic("oops") }},
	}, nil)
	r.Wait()
	g1, _ := r.Get(ctx, j1.ID)
	g2, _ := r.Get(ctx, j2.ID)
	if g1.State != StateFailed || g1.Error != "nginx -t failed" {
		t.Fatalf("failed job %+v", g1)
	}
	if g2.State != StateFailed || !strings.Contains(g2.Error, "oops") {
		t.Fatalf("panicking job %+v", g2)
	}
	list, _ := r.List(ctx, 10)
	if len(list) != 2 {
		t.Fatalf("list %d", len(list))
	}
}

func TestRecoverMarksInterrupted(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	r.db.Exec(`INSERT INTO jobs (id, kind, target, title, state, steps, created_at) VALUES ('old', 'x', 'y', 'z', 'running', '[]', 1)`)
	if cut, err := r.Recover(ctx); err != nil || len(cut) != 1 || cut[0].ID != "old" {
		t.Fatalf("recover: %v %+v", err, cut)
	}
	j, _ := r.Get(ctx, "old")
	if j.State != StateInterrupted {
		t.Fatalf("state %s", j.State)
	}
}

func TestLogIsCapped(t *testing.T) {
	r := newRunner(t)
	j, _ := r.Submit(context.Background(), "test", "z", "Chatty", 0, []Step{{"Spam", func(_ context.Context, p *Progress) error {
		for i := 0; i < 2000; i++ {
			p.Logf("%s", strings.Repeat("x", 100))
		}
		return nil
	}}}, nil)
	r.Wait()
	got, _ := r.Get(context.Background(), j.ID)
	if utf8.RuneCountInString(got.Log) > maxLog || !strings.HasSuffix(got.Log, "✓ Done\n") {
		t.Fatalf("log length %d", len(got.Log))
	}
}
