// Package jobs runs long operations in the background and keeps their logs.
package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

const (
	StateRunning     = "running"
	StateSucceeded   = "succeeded"
	StateFailed      = "failed"
	StateInterrupted = "interrupted"

	maxLog = 64 * 1024
)

type Step struct {
	Name string
	Run  func(ctx context.Context, p *Progress) error
}

type Job struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Target     string    `json:"target"`
	Title      string    `json:"title"`
	State      string    `json:"state"`
	Steps      []string  `json:"steps"`
	Step       int       `json:"step"`
	Log        string    `json:"log"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

type Message string

func (m Message) Error() string { return string(m) }

const ErrBusy = Message("Another operation on this is still running. Wait for it to finish.")

type Runner struct {
	db  *store.DB
	log *slog.Logger
	now func() time.Time

	mu      sync.Mutex
	targets map[string]string
	wg      sync.WaitGroup
	timeout time.Duration
}

func NewRunner(db *store.DB, log *slog.Logger) *Runner {
	return &Runner{db: db, log: log, now: time.Now, targets: map[string]string{}, timeout: 30 * time.Minute}
}

func (r *Runner) Recover(ctx context.Context) ([]Job, error) {
	cut, err := r.query(ctx, `WHERE state = 'running'`)
	if err != nil {
		return nil, err
	}
	if len(cut) == 0 {
		return nil, nil
	}
	if _, err := r.db.ExecContext(ctx, `UPDATE jobs SET state = 'interrupted', error = 'The panel restarted while this was running.', finished_at = ?
		WHERE state = 'running'`, r.now().Unix()); err != nil {
		return nil, err
	}
	return cut, nil
}

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *Runner) Submit(ctx context.Context, kind, target, title string, actorID int64, steps []Step, onDone func(context.Context, error)) (Job, error) {
	return r.SubmitTimeout(ctx, 0, kind, target, title, actorID, steps, onDone)
}

func (r *Runner) SubmitTimeout(ctx context.Context, timeout time.Duration, kind, target, title string, actorID int64, steps []Step, onDone func(context.Context, error)) (Job, error) {
	if timeout <= 0 {
		timeout = r.timeout
	}
	r.mu.Lock()
	if _, busy := r.targets[target]; busy {
		r.mu.Unlock()
		return Job{}, ErrBusy
	}
	j := Job{ID: newID(), Kind: kind, Target: target, Title: title, State: StateRunning, CreatedAt: r.now().UTC().Truncate(time.Second)}
	for _, s := range steps {
		j.Steps = append(j.Steps, s.Name)
	}
	names, _ := json.Marshal(j.Steps)
	var actor any
	if actorID != 0 {
		actor = actorID
	}
	if _, err := r.db.ExecContext(ctx, `INSERT INTO jobs (id, kind, target, title, state, steps, actor_id, created_at) VALUES (?, ?, ?, ?, 'running', ?, ?, ?)`,
		j.ID, kind, target, title, string(names), actor, j.CreatedAt.Unix()); err != nil {
		r.mu.Unlock()
		return Job{}, err
	}
	r.targets[target] = j.ID
	r.mu.Unlock()

	r.wg.Add(1)
	go r.run(j, steps, onDone, timeout)
	return j, nil
}

func (r *Runner) run(j Job, steps []Step, onDone func(context.Context, error), timeout time.Duration) {
	defer r.wg.Done()
	defer func() {
		r.mu.Lock()
		delete(r.targets, j.Target)
		r.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	p := &Progress{r: r, id: j.ID}
	var err error
	for i, s := range steps {
		p.setStep(i)
		p.Logf("▸ %s", s.Name)
		if err = runStep(ctx, s, p); err != nil {
			p.Logf("✗ %s", err)
			break
		}
	}
	if onDone != nil {
		onDone(ctx, err)
	}
	state, msg := StateSucceeded, ""
	if err != nil {
		state, msg = StateFailed, err.Error()
	} else {
		p.Logf("✓ Done")
	}
	if _, dbErr := r.db.ExecContext(context.Background(), `UPDATE jobs SET state = ?, error = ?, finished_at = ? WHERE id = ?`,
		state, format.Truncate(msg, 2000), r.now().Unix(), j.ID); dbErr != nil {
		r.log.Error("finish job", "job", j.ID, "err", dbErr)
	}
	r.log.Info("job finished", "job", j.ID, "kind", j.Kind, "target", j.Target, "state", state)
}

func runStep(ctx context.Context, s Step, p *Progress) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("internal error in %q: %v", s.Name, rec)
		}
	}()
	return s.Run(ctx, p)
}

func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) Busy(target string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.targets[target]
	return ok
}

type Progress struct {
	r  *Runner
	id string
	mu sync.Mutex
}

// JobID is the job the step belongs to.
func (p *Progress) JobID() string { return p.id }

func (p *Progress) setStep(i int) {
	p.r.db.ExecLogged(context.Background(), p.r.log, `UPDATE jobs SET step = ? WHERE id = ?`, i, p.id)
}

func (p *Progress) Logf(format string, args ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line := fmt.Sprintf(format, args...)
	line = strings.TrimRight(line, "\n") + "\n"
	_, err := p.r.db.ExecContext(context.Background(), `UPDATE jobs SET log = substr(log || ?, -?) WHERE id = ?`, line, maxLog, p.id)
	if err != nil {
		p.r.log.Warn("job log", "job", p.id, "err", err)
	}
}

func (r *Runner) Get(ctx context.Context, id string) (Job, error) {
	rows, err := r.query(ctx, `WHERE id = ?`, id)
	if err != nil {
		return Job{}, err
	}
	if len(rows) == 0 {
		return Job{}, sql.ErrNoRows
	}
	return rows[0], nil
}

func (r *Runner) List(ctx context.Context, limit int) ([]Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return r.query(ctx, `ORDER BY created_at DESC LIMIT ?`, limit)
}

func Running(ctx context.Context, db *store.DB, since time.Time) ([]Job, error) {
	r := &Runner{db: db}
	return r.query(ctx, `WHERE state = 'running' AND created_at >= ? ORDER BY created_at`, since.Unix())
}

func (r *Runner) RunningNow(ctx context.Context) ([]Job, error) {
	return r.query(ctx, `WHERE state = 'running' ORDER BY created_at`)
}

func (r *Runner) ListKind(ctx context.Context, kind string, limit int) ([]Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return r.query(ctx, `WHERE kind = ? ORDER BY created_at DESC LIMIT ?`, kind, limit)
}

func (r *Runner) query(ctx context.Context, where string, args ...any) ([]Job, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, kind, target, title, state, steps, step, log, error, created_at, finished_at FROM jobs `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var steps string
		var created, finished int64
		if err := rows.Scan(&j.ID, &j.Kind, &j.Target, &j.Title, &j.State, &steps, &j.Step, &j.Log, &j.Error, &created, &finished); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(steps), &j.Steps)
		j.CreatedAt = time.Unix(created, 0).UTC()
		if finished > 0 {
			j.FinishedAt = time.Unix(finished, 0).UTC()
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
