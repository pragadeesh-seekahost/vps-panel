package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// One measurement of the panel (skpanel) and its root agent (skpanel-agent).
type soakSample struct {
	Round                    int
	PanelRSS, AgentRSS       int64 // KB
	PanelFDs, AgentFDs       int64
	PanelThreads, AgentThr   int64
	DataKB, LogKB, JournalKB int64
}

func sampleServer(round int) soakSample {
	p, a := unitProc("skpanel"), unitProc("skpanel-agent")
	return soakSample{
		Round: round, PanelRSS: p.rss, AgentRSS: a.rss, PanelFDs: p.fds, AgentFDs: a.fds, PanelThreads: p.threads, AgentThr: a.threads,
		DataKB: diskKB("/var/lib/skpanel"), LogKB: diskKB("/var/log/skpanel"), JournalKB: diskKB("/var/log/journal"),
	}
}

type procUse struct{ rss, fds, threads int64 }

func unitProc(unit string) procUse {
	out, err := exec.Command("systemctl", "show", "--property=MainPID", "--value", unit).Output()
	pid := strings.TrimSpace(string(out))
	expect(err == nil && pid != "" && pid != "0", "%s is not running: %v", unit, err)
	f, err := os.Open("/proc/" + pid + "/status")
	expect(err == nil, "read %s's status: %v", unit, err)
	defer f.Close()
	var u procUse
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), ":")
		n, _ := strconv.ParseInt(strings.Fields(v + " 0")[0], 10, 64)
		switch k {
		case "VmRSS":
			u.rss = n
		case "Threads":
			u.threads = n
		}
	}
	fds, err := os.ReadDir("/proc/" + pid + "/fd")
	expect(err == nil, "list %s's open files: %v", unit, err)
	u.fds = int64(len(fds))
	return u
}

func diskKB(dir string) int64 {
	out, err := exec.Command("du", "-sk", dir).Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	return n
}

// writeSamples rewrites the CSV every round, so the file is complete whenever the job stops.
func writeSamples(dir string, samples []soakSample) {
	f, err := os.Create(filepath.Join(dir, "soak.csv"))
	expect(err == nil, "write soak.csv: %v", err)
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"minute", "panel_rss_kb", "agent_rss_kb", "panel_fds", "agent_fds", "panel_threads", "agent_threads", "data_kb", "log_kb", "journal_kb"})
	for _, s := range samples {
		_ = w.Write(fieldsOf(s))
	}
	w.Flush()
}

func fieldsOf(s soakSample) []string {
	n := []int64{int64(s.Round) * int64(soakRound/time.Minute), s.PanelRSS, s.AgentRSS, s.PanelFDs, s.AgentFDs, s.PanelThreads, s.AgentThr, s.DataKB, s.LogKB, s.JournalKB}
	out := make([]string, len(n))
	for i, v := range n {
		out[i] = strconv.FormatInt(v, 10)
	}
	return out
}

// soakVisitors keeps two visitors on each website until the returned function is called: pages,
// and missing pages for the visitor stats' "not found" list.
func soakVisitors() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ctx.Err() == nil; i++ {
			for _, url := range []string{"http://" + soakApp + "/", "http://" + soakPHP + "/ci.php", fmt.Sprintf("http://%s/missing-%d", soakPHP, i%50)} {
				soakVisit(ctx, url)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
	return func() { cancel(); <-done }
}

func soakVisit(ctx context.Context, url string) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) soak-visitor")
	if resp, err := appHTTP.Do(req); err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}

// judgeSamples leaves out the first fifth of the run while caches fill, then compares the first
// and the last quarter of the rest: memory, open files and threads must level off, and the
// panel's data and logs must grow slowly enough for a month on a small disk.
func judgeSamples(samples []soakSample) error {
	rest := samples[len(samples)/5:]
	q := len(rest) / 4
	if q < 2 {
		return errors.New("the soak test ran too short to judge")
	}
	early, late := rest[:q], rest[len(rest)-q:]
	var bad []string
	check := func(name string, get func(soakSample) int64, grew func(e, l int64) bool) {
		e, l := mean(early, get), mean(late, get)
		fmt.Printf("%-14s first %8d  last %8d\n", name, e, l)
		if grew(e, l) {
			bad = append(bad, fmt.Sprintf("%s went from %d to %d", name, e, l))
		}
	}
	memory := func(e, l int64) bool { return l > e+e/4+10*1024 } // KB
	count := func(e, l int64) bool { return l > e+10 }
	check("panel memory", func(s soakSample) int64 { return s.PanelRSS }, memory)
	check("agent memory", func(s soakSample) int64 { return s.AgentRSS }, memory)
	check("panel files", func(s soakSample) int64 { return s.PanelFDs }, count)
	check("agent files", func(s soakSample) int64 { return s.AgentFDs }, count)
	check("panel threads", func(s soakSample) int64 { return s.PanelThreads }, count)
	check("agent threads", func(s soakSample) int64 { return s.AgentThr }, count)
	bad = append(bad, monthlyGrowth(rest, "panel data", func(s soakSample) int64 { return s.DataKB })...)
	bad = append(bad, monthlyGrowth(rest, "panel logs", func(s soakSample) int64 { return s.LogKB })...)
	if len(bad) > 0 {
		return errors.New("the panel kept growing: " + strings.Join(bad, "; "))
	}
	fmt.Println("ok: over the soak, the panel's memory, open files and threads levelled off, and its data and logs grow slowly")
	return nil
}

func mean(s []soakSample, get func(soakSample) int64) int64 {
	var t int64
	for _, x := range s {
		t += get(x)
	}
	return t / int64(len(s))
}

// monthlyGrowth extends the growth seen in the run to 30 days; more than 512 MB is too much.
func monthlyGrowth(s []soakSample, name string, get func(soakSample) int64) []string {
	minutes := float64(s[len(s)-1].Round-s[0].Round) * soakRound.Minutes()
	month := float64(get(s[len(s)-1])-get(s[0])) / minutes * 60 * 24 * 30 / 1024
	fmt.Printf("%-14s %+.0f MB in 30 days at this rate\n", name, month)
	if month > 512 {
		return []string{fmt.Sprintf("%s would grow by %.0f MB in 30 days", name, month)}
	}
	return nil
}
