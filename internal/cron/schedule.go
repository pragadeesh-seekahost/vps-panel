// Package cron parses crontab schedules, computes their next run times and
// describes them in plain words. It accepts what Debian's cron accepts in
// the five time fields, plus the @hourly-style shortcuts.
package cron

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"
)

// Schedule is a parsed five-field schedule.
type Schedule struct {
	minute, hour, dom, month, dow uint64
	domStar, dowStar              bool
	text                          string
}

type field struct {
	name     string
	min, max int
	names    map[string]int
}

var (
	minuteF = field{"minute", 0, 59, nil}
	hourF   = field{"hour", 0, 23, nil}
	domF    = field{"day of month", 1, 31, nil}
	monthF  = field{"month", 1, 12, map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}}
	dowF    = field{"day of week", 0, 7, map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}}
)

var shortcuts = map[string]string{
	"@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *", "@monthly": "0 0 1 * *",
	"@weekly": "0 0 * * 0", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@hourly": "0 * * * *",
}

// Error is a validation message for the person typing the schedule.
type Error string

func (e Error) Error() string { return string(e) }

// Parse checks a schedule such as "*/5 * * * *" or "@daily".
func Parse(s string) (Schedule, error) {
	text := strings.Join(strings.Fields(s), " ")
	if text == "@reboot" {
		return Schedule{}, Error("@reboot is not supported; choose a time-based schedule")
	}
	expanded := text
	if v, ok := shortcuts[strings.ToLower(text)]; ok {
		expanded = v
	}
	parts := strings.Fields(expanded)
	if len(parts) != 5 {
		return Schedule{}, Error("a schedule has five parts: minute hour day-of-month month day-of-week")
	}
	var sc Schedule
	var err error
	if sc.minute, err = parseField(parts[0], minuteF); err != nil {
		return sc, err
	}
	if sc.hour, err = parseField(parts[1], hourF); err != nil {
		return sc, err
	}
	if sc.dom, err = parseField(parts[2], domF); err != nil {
		return sc, err
	}
	if sc.month, err = parseField(parts[3], monthF); err != nil {
		return sc, err
	}
	if sc.dow, err = parseField(parts[4], dowF); err != nil {
		return sc, err
	}
	if sc.dow&(1<<7) != 0 { // 7 is Sunday too
		sc.dow = sc.dow&^(1<<7) | 1
	}
	sc.domStar = strings.HasPrefix(parts[2], "*")
	sc.dowStar = strings.HasPrefix(parts[4], "*")
	sc.text = text
	return sc, nil
}

func parseField(s string, f field) (uint64, error) {
	var set uint64
	for item := range strings.SplitSeq(s, ",") {
		rangePart, stepPart, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepPart)
			if err != nil || n < 1 || n > f.max {
				return 0, Error(fmt.Sprintf("%q is not a valid step for the %s", stepPart, f.name))
			}
			step = n
		}
		lo, hi := f.min, f.max
		switch {
		case rangePart == "*":
		case strings.Contains(rangePart, "-"):
			a, b, _ := strings.Cut(rangePart, "-")
			var err error
			if lo, err = f.value(a); err != nil {
				return 0, err
			}
			if hi, err = f.value(b); err != nil {
				return 0, err
			}
			if lo > hi {
				return 0, Error(fmt.Sprintf("the range %s in the %s goes backwards", rangePart, f.name))
			}
		default:
			v, err := f.value(rangePart)
			if err != nil {
				return 0, err
			}
			lo = v
			if !hasStep {
				hi = v
			}
		}
		for v := lo; v <= hi; v += step {
			set |= 1 << uint(v)
		}
	}
	return set, nil
}

func (f field) value(s string) (int, error) {
	if v, ok := f.names[strings.ToLower(s)]; ok {
		return v, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < f.min || v > f.max {
		return 0, Error(fmt.Sprintf("%q is not a valid %s (%d-%d)", s, f.name, f.min, f.max))
	}
	return v, nil
}

// String returns the schedule as it goes into the crontab.
func (s Schedule) String() string { return s.text }

func has(set uint64, v int) bool { return set&(1<<uint(v)) != 0 }

func (s Schedule) dayMatches(t time.Time) bool {
	dom, dow := has(s.dom, t.Day()), has(s.dow, int(t.Weekday()))
	// As in cron: if both day fields are restricted, either may match.
	if !s.domStar && !s.dowStar {
		return dom || dow
	}
	return dom && dow
}

// Next returns the first run time strictly after t (in t's location), or
// the zero time if the schedule never runs (e.g. 30 February).
func (s Schedule) Next(t time.Time) time.Time {
	t = t.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		if !has(s.month, int(t.Month())) {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !s.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !has(s.hour, t.Hour()) {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if !has(s.minute, t.Minute()) {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

var dayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func single(set uint64) (int, bool) {
	if bits.OnesCount64(set) != 1 {
		return 0, false
	}
	return bits.TrailingZeros64(set), true
}

func full(set uint64, f field) bool {
	for v := f.min; v <= f.max; v++ {
		if f.name == "day of week" && v == 7 {
			continue
		}
		if !has(set, v) {
			return false
		}
	}
	return true
}

// Describe puts common schedules into words and falls back to the
// schedule itself for unusual ones.
func (s Schedule) Describe() string {
	everyDay := full(s.dom, domF) && full(s.month, monthF) && full(s.dow, dowF)
	m, mOK := single(s.minute)
	h, hOK := single(s.hour)
	switch {
	case full(s.minute, minuteF) && full(s.hour, hourF) && everyDay:
		return "Every minute"
	case everyDay && full(s.hour, hourF):
		if mOK {
			return fmt.Sprintf("Every hour at minute %d", m)
		}
		if step := evenStep(s.minute, 60); step > 0 && has(s.minute, 0) {
			return fmt.Sprintf("Every %d minutes", step)
		}
	case everyDay && mOK && hOK:
		return fmt.Sprintf("Every day at %02d:%02d", h, m)
	case everyDay && mOK && has(s.hour, 0):
		if step := evenStep(s.hour, 24); step > 0 {
			return fmt.Sprintf("Every %d hours at minute %d", step, m)
		}
	case mOK && hOK && full(s.dom, domF) && full(s.month, monthF):
		if d, ok := single(s.dow); ok {
			return fmt.Sprintf("Every %s at %02d:%02d", dayNames[d], h, m)
		}
	case mOK && hOK && full(s.month, monthF) && full(s.dow, dowF):
		if d, ok := single(s.dom); ok {
			return fmt.Sprintf("Monthly on day %d at %02d:%02d", d, h, m)
		}
	}
	return s.text
}

// evenStep returns n if the set is exactly {0, n, 2n, ...} below max.
func evenStep(set uint64, max int) int {
	for n := 2; n < max; n++ {
		var want uint64
		for v := 0; v < max; v += n {
			want |= 1 << uint(v)
		}
		if want == set {
			return n
		}
	}
	return 0
}
