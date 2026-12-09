package agent

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// A busy site's month: a million log lines, 100,000 visitors, 50,000 different pages. Read in
// chunks, with memory and time bounded. Run with SKPANEL_LOAD_TEST=1 (writes about 250 MB).
func TestStatsMillionLinesLoad(t *testing.T) {
	if os.Getenv("SKPANEL_LOAD_TEST") != "1" {
		t.Skip("load test: set SKPANEL_LOAD_TEST=1")
	}
	const lines = 1_000_000
	w, log := statsStack(t)
	f, err := os.Create(log)
	if err != nil {
		t.Fatal(err)
	}
	bw := bufio.NewWriter(f)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := range lines {
		at := start.Add(time.Duration(i) * 30 * 24 * time.Hour / lines).Format(time.RFC3339)
		ip := fmt.Sprintf("81.%d.%d.%d", i%100000/65536, i%100000/256%256, i%256)
		bw.WriteString(logLineJSON(at, ip, "GET", fmt.Sprintf("/page-%d/", i%50000), 200, 5000, "https://www.google.com/", firefox))
	}
	if err := bw.Flush(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	ctx := context.Background()
	params := agentproto.SiteStatsParams{Slug: "examplecom", Hosts: []string{"example.com"}, Key: statsKey}
	var total, calls int
	var peak uint64
	began := time.Now()
	for {
		res, err := w.SiteStats(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		calls++
		total += res.Lines
		for day, d := range res.Days {
			if n := len(d.Top[agentproto.StatsPages]); n > statsMaxKeys+1 { // the cap, plus one row for the rest
				t.Fatalf("%s keeps %d pages", day, n)
			}
		}
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		peak = max(peak, m.HeapInuse)
		params.Inode, params.Offset = res.Inode, res.Offset
		if !res.More {
			break
		}
	}
	took := time.Since(began)
	if total != lines {
		t.Fatalf("read %d lines of %d", total, lines)
	}
	t.Logf("%d lines in %d calls, %s, heap peak %d MB", total, calls, took.Round(time.Millisecond), peak>>20)
	if took > time.Minute || peak > 256<<20 {
		t.Fatalf("too slow or too big: %s, %d MB", took, peak>>20)
	}
}
