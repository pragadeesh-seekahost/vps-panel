// Package jobstest stops a job the way a killed panel does, for tests.
package jobstest

import (
	"context"
	"runtime"
	"sync"
)

type Caller interface {
	Call(ctx context.Context, op string, params, result any) error
}

type byTest struct{}

// ByTest marks the test's own calls; a job's steps run on a context of their own.
func ByTest(ctx context.Context) context.Context {
	return context.WithValue(ctx, byTest{}, true)
}

// Dying passes calls to the server until the At-th call a job makes: there the job's goroutine
// stops, as when the panel process is killed, and the job stays "running". With Err set, that call
// returns Err instead, as when the agent stops in the middle of a job.
type Dying struct {
	Caller
	At   int
	Err  error
	mu   sync.Mutex
	n    int
	died bool
}

func (d *Dying) Call(ctx context.Context, op string, params, result any) error {
	if ctx.Value(byTest{}) == nil {
		d.mu.Lock()
		d.n++
		die := d.n == d.At && !d.died
		d.died = d.died || die
		d.mu.Unlock()
		if die && d.Err != nil {
			return d.Err
		}
		if die {
			runtime.Goexit()
		}
	}
	return d.Caller.Call(ctx, op, params, result)
}

// Died tells whether the job reached the At-th call; false when it makes fewer calls.
func (d *Dying) Died() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.died
}
