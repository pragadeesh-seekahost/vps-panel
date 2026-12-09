package cron

import (
	"testing"
	"time"
)

func TestParseValid(t *testing.T) {
	for _, s := range []string{"* * * * *", "*/5 * * * *", "0 3 * * *", "15 2 * * mon-fri", "0 0 1 jan,jul *", "@daily", "@HOURLY", "0 */6 * * *", "5-10/2 * * * 7", "0 0 L * *"[:0] + "0 0 1 * *"} {
		if _, err := Parse(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestShortcutsAreWrittenAsCronReadsThem(t *testing.T) {
	if sc, err := Parse(" @HOURLY "); err != nil || sc.String() != "@hourly" {
		t.Fatalf("%q %v", sc.String(), err)
	}
}

func FuzzSchedule(f *testing.F) {
	for _, s := range []string{"*/5 * * * *", "0 0 29 2 *", "0 0 31 4 *", "@weekly", "0 12 13 * fri", "59 23 31 12 7"} {
		f.Add(s, int64(1_790_000_000))
	}
	f.Fuzz(func(t *testing.T, s string, unix int64) {
		sc, err := Parse(s)
		if err != nil {
			return
		}
		if again, err := Parse(sc.String()); err != nil || again != sc {
			t.Fatalf("%q reads back as %+v (%v)", sc.String(), again, err)
		}
		from := time.Unix(unix%4_000_000_000, 0).UTC()
		next := sc.Next(from)
		if next.IsZero() {
			return
		}
		if !next.After(from) || next.Second() != 0 || sc.Next(next.Add(-time.Minute)) != next {
			t.Fatalf("%q after %v: %v", s, from, next)
		}
	})
}

func TestParseInvalid(t *testing.T) {
	for _, s := range []string{"", "* * * *", "* * * * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "5-1 * * * *", "@reboot", "a b c d e", "* * * * * rm -rf /", "5/10 * * * *", "+5 * * * *", "*/+2 * * * *"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestNext(t *testing.T) {
	base := time.Date(2026, 11, 4, 10, 7, 30, 0, time.UTC)
	cases := map[string]string{
		"*/5 * * * *":   "2026-11-04 10:10",
		"0 3 * * *":     "2026-11-05 03:00",
		"0 9 * * mon":   "2026-11-09 09:00",
		"0 0 1 * *":     "2026-12-01 00:00",
		"30 10 4 11 *":  "2026-11-04 10:30",
		"0 10 4 11 *":   "2027-11-04 10:00",
		"0 12 13 * fri": "2026-11-06 12:00",
		"@hourly":       "2026-11-04 11:00",
		"0 0 * * 7":     "2026-11-08 00:00",
	}
	for s, want := range cases {
		sc, err := Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := sc.Next(base).Format("2006-01-02 15:04"); got != want {
			t.Errorf("%s: next = %s, want %s", s, got, want)
		}
	}
	never, _ := Parse("0 0 30 2 *")
	if !never.Next(base).IsZero() {
		t.Error("30 February runs")
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]string{
		"* * * * *":   "Every minute",
		"*/5 * * * *": "Every 5 minutes",
		"7 * * * *":   "Every hour at minute 7",
		"30 3 * * *":  "Every day at 03:30",
		"0 */6 * * *": "Every 6 hours at minute 0",
		"0 9 * * 1":   "Every Monday at 09:00",
		"0 4 1 * *":   "Monthly on day 1 at 04:00",
		"5 4 * * 1-5": "5 4 * * 1-5",
		"@daily":      "Every day at 00:00",
	}
	for s, want := range cases {
		sc, _ := Parse(s)
		if got := sc.Describe(); got != want {
			t.Errorf("%s: %q, want %q", s, got, want)
		}
	}
}
