package main

import (
	"context"
	"errors"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/updater"
)

type fakeChecker struct {
	res     updater.CheckResult
	applied bool
}

func (f *fakeChecker) Check(context.Context) (updater.CheckResult, error) { return f.res, nil }
func (f *fakeChecker) Apply(context.Context) (updater.CheckResult, error) {
	f.applied = true
	return f.res, nil
}

func TestAutoUpdateWaitsForRunningJobs(t *testing.T) {
	always := updater.Policy{Auto: true, Window: ""}
	cases := []struct {
		name  string
		res   updater.CheckResult
		busy  []string
		err   error
		apply bool
	}{
		{"idle", updater.CheckResult{Available: true, Latest: "2.0.0"}, nil, nil, true},
		{"backup running", updater.CheckResult{Available: true, Latest: "2.0.0"}, []string{"Back up: nightly"}, nil, false},
		{"forced but busy", updater.CheckResult{Available: true, Forced: true, Latest: "2.0.0"}, []string{"Restore example.com"}, nil, false},
		// A panel whose database can't be read runs nothing; the update may fix it.
		{"database unreadable", updater.CheckResult{Available: true, Latest: "2.0.0"}, nil, errors.New("locked"), true},
		{"nothing new", updater.CheckResult{}, nil, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := &fakeChecker{res: c.res}
			busy := func(context.Context) ([]string, error) { return c.busy, c.err }
			if err := autoUpdate(context.Background(), u, always, busy); err != nil {
				t.Fatal(err)
			}
			if u.applied != c.apply {
				t.Fatalf("applied = %v, want %v", u.applied, c.apply)
			}
		})
	}
}
