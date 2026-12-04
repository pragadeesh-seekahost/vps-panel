package metrics

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const fixture = "testdata/root"

func TestParsers(t *testing.T) {
	cpu, err := readCPU(fixture)
	if err != nil || cpu.user != 1000 || cpu.steal != 100 || cpu.total() != 10000 {
		t.Fatalf("cpu %+v %v", cpu, err)
	}
	m, err := readMem(fixture)
	if err != nil || m.total != 4000000*1024 || m.swapFree != 1500000*1024 {
		t.Fatalf("mem %+v %v", m, err)
	}
	rx, tx, err := readNet(fixture)
	if err != nil || rx != 1000000 || tx != 500000 {
		t.Fatalf("net rx=%d tx=%d (lo and veth must be excluded) %v", rx, tx, err)
	}
	rd, wr, err := readDisk(fixture)
	if err != nil || rd != 2000*512 || wr != 1000*512 {
		t.Fatalf("disk rd=%d wr=%d (partitions and loop must be excluded) %v", rd, wr, err)
	}
	mounts, err := readMounts(fixture)
	if err != nil || len(mounts) != 1 || mounts[0] != "/" {
		t.Fatalf("mounts %v (one per device, no snaps/tmpfs) %v", mounts, err)
	}
	if n := countProcs(fixture); n != 2 {
		t.Fatalf("procs %d", n)
	}
}

func TestCollectorRates(t *testing.T) {
	c := NewCollector(fixture)
	c.statfs = func(_ string, st *unix.Statfs_t) error {
		st.Bsize, st.Blocks, st.Bavail, st.Files, st.Ffree = 4096, 1000, 250, 100, 90
		return nil
	}
	t0 := time.Unix(1_800_000_000, 0)
	first := c.Collect(t0)
	if _, ok := first.Values[CPUUsed]; ok {
		t.Fatal("first sample must not report a CPU rate")
	}
	if first.Values[MemUsedPct] != 25 || first.Values[SwapUsedPct] != 25 {
		t.Fatalf("memory %v / swap %v", first.Values[MemUsedPct], first.Values[SwapUsedPct])
	}
	if first.Values[FSSeries(FSUsedPct, "/")] != 75 || first.Values[FSSeries(FSInodesPct, "/")] != 10 {
		t.Fatalf("fs %v", first.Values)
	}
	// Same counters 10 s later: no CPU time passed, rates are zero.
	c.prevCPU.user -= 500
	c.prevCPU.idle -= 500
	c.prevRx -= 10000
	second := c.Collect(t0.Add(10 * time.Second))
	if second.Values[CPUUsed] != 50 {
		t.Fatalf("cpu used %v, want 50", second.Values[CPUUsed])
	}
	if second.Values[NetRx] != 1000 || second.Values[NetTx] != 0 {
		t.Fatalf("net rx %v tx %v", second.Values[NetRx], second.Values[NetTx])
	}
}

func TestStoreRollupAndQuery(t *testing.T) {
	ctx := context.Background()
	st, err := OpenStore(ctx, filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := time.Unix(1_800_000_000/3600*3600, 0) // hour-aligned
	for i := 0; i < 6*15; i++ {                   // 15 minutes of 10 s samples
		st.Write(ctx, Sample{Time: base.Add(time.Duration(i) * 10 * time.Second), Values: map[string]float64{
			CPUUsed: float64(i % 6 * 10), FSSeries(FSUsedPct, "/"): 40, FSSeries(FSUsedPct, "/home"): 60,
		}})
	}
	if err := st.Rollup(ctx, base.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	minute := Tiers[1]
	got, err := st.Query(ctx, []string{CPUUsed, FSUsedPct + ":*"}, base, base.Add(time.Hour), minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[CPUUsed]) != 15 || got[CPUUsed][0].V != 25 { // avg of 0,10,20,30,40,50
		t.Fatalf("1-minute points: %d, first %v", len(got[CPUUsed]), got[CPUUsed])
	}
	if len(got[FSSeries(FSUsedPct, "/home")]) != 15 || len(got[FSSeries(FSUsedPct, "/")]) != 15 {
		t.Fatalf("wildcard query: %v", got)
	}
	five, _ := st.Query(ctx, []string{CPUUsed}, base, base.Add(time.Hour), Tiers[2])
	if len(five[CPUUsed]) != 3 {
		t.Fatalf("5-minute points: %d", len(five[CPUUsed]))
	}
	// Rolling up again is idempotent.
	st.Rollup(ctx, base.Add(15*time.Minute))
	again, _ := st.Query(ctx, []string{CPUUsed}, base, base.Add(time.Hour), minute)
	if len(again[CPUUsed]) != 15 {
		t.Fatal("rollup not idempotent")
	}
	// Retention: three days later raw points are gone, minute points remain.
	st.Rollup(ctx, base.Add(72*time.Hour))
	raw, _ := st.Query(ctx, []string{CPUUsed}, base, base.Add(time.Hour), Tiers[0])
	kept, _ := st.Query(ctx, []string{CPUUsed}, base, base.Add(time.Hour), minute)
	if len(raw[CPUUsed]) != 0 || len(kept[CPUUsed]) != 15 {
		t.Fatalf("retention: raw %d, minute %d", len(raw[CPUUsed]), len(kept[CPUUsed]))
	}
	mounts, _ := st.Mounts(ctx, time.Unix(0, 0))
	if len(mounts) != 0 { // raw points pruned
		t.Fatalf("mounts %v", mounts)
	}
}

func TestResolution(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		time.Hour:            10 * time.Second,
		6 * time.Hour:        time.Minute,
		24 * time.Hour:       5 * time.Minute,
		7 * 24 * time.Hour:   time.Hour,
		365 * 24 * time.Hour: time.Hour,
	}
	for rng, want := range cases {
		if got := Resolution(rng, 400); got.Step != want {
			t.Errorf("range %v: step %v, want %v", rng, got.Step, want)
		}
	}
}

func TestServiceSubscribe(t *testing.T) {
	st, _ := OpenStore(context.Background(), filepath.Join(t.TempDir(), "m.db"))
	defer st.Close()
	svc := NewService(st, NewCollector(fixture), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ch, cancel := svc.Subscribe()
	svc.Collect(context.Background(), time.Now())
	select {
	case s := <-ch:
		if s.Values[MemUsedPct] == 0 {
			t.Fatal("empty sample")
		}
	case <-time.After(time.Second):
		t.Fatal("no sample delivered")
	}
	cancel()
	cancel() // idempotent
	if svc.Latest().Time.IsZero() {
		t.Fatal("latest not kept")
	}
}
