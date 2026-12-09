package cron

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every schedule the panel accepts must be accepted by the system's cron.
func TestScheduleReal(t *testing.T) {
	slug := os.Getenv("SKPANEL_TEST_SITE")
	if slug == "" || os.Geteuid() != 0 {
		t.Skip("needs root and SKPANEL_TEST_SITE")
	}
	user := "s_" + slug
	fields := [][]string{
		{"*", "*/7", "0", "59", "5-10", "5-10/2", "0,15,30,45", "1-3,7"},
		{"*", "*/2", "23", "0-6/3"},
		{"*", "1", "31", "1-15", "*/10"},
		{"*", "jan", "DEC", "1-6", "jan-mar", "*/3"},
		{"*", "0", "7", "sun", "MON-FRI", "1-5/2", "sat,sun"},
	}
	schedules := []string{"@reboot", "@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly", "@Daily"}
	var combine func(prefix []string)
	combine = func(prefix []string) {
		if len(prefix) == len(fields) {
			schedules = append(schedules, strings.Join(prefix, " "))
			return
		}
		for _, v := range fields[len(prefix)] {
			combine(append(prefix[:len(prefix):len(prefix)], v))
		}
	}
	combine(nil)

	var tab strings.Builder
	accepted := 0
	for _, s := range schedules {
		sc, err := Parse(s)
		if err != nil {
			continue
		}
		tab.WriteString(sc.String() + " true\n")
		accepted++
	}
	if accepted < 1000 {
		t.Fatalf("the panel accepted only %d of %d schedules", accepted, len(schedules))
	}
	file := filepath.Join(t.TempDir(), "crontab")
	if err := os.WriteFile(file, []byte(tab.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec.Command("crontab", "-u", user, "-r").Run() })
	if out, err := exec.Command("crontab", "-u", user, file).CombinedOutput(); err != nil {
		t.Fatalf("cron refuses a schedule the panel accepts: %s", out)
	}
}
