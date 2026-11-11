package agent

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

func TestRenderCrontab(t *testing.T) {
	got := RenderCrontab("shop", []agentproto.CronJob{
		{ID: 7, Schedule: "*/5  * * * *", Command: "php wp-cron.php"},
		{ID: 9, Schedule: "@daily", Command: `date +%Y-%m-%d >> stamp.txt`},
	})
	want := `# Managed by skpanel: edit cron jobs in the panel. Changes here are overwritten.
SHELL=/bin/bash
PATH=/usr/local/bin:/usr/bin:/bin
MAILTO=""
*/5 * * * * cd /home/s_shop/public && { php wp-cron.php ; } > /home/s_shop/logs/cron-7.log 2>&1; echo "[exit $? at $(date '+\%F \%T')]" >> /home/s_shop/logs/cron-7.log
@daily cd /home/s_shop/public && { date +\%Y-\%m-\%d >> stamp.txt ; } > /home/s_shop/logs/cron-9.log 2>&1; echo "[exit $? at $(date '+\%F \%T')]" >> /home/s_shop/logs/cron-9.log
`
	if got != want {
		t.Errorf("crontab:\n%s\nwant:\n%s", got, want)
	}
}

func TestCronParams(t *testing.T) {
	ok := cronSetParams{Slug: "shop", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "0 3 * * *", Command: "php artisan schedule:run"}}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]cronSetParams{
		"newline":      {Slug: "shop", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "* * * * *", Command: "true\n* * * * * root evil"}}},
		"bad schedule": {Slug: "shop", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "* * * *", Command: "true"}}},
		"no id":        {Slug: "shop", Jobs: []agentproto.CronJob{{Schedule: "* * * * *", Command: "true"}}},
		"empty":        {Slug: "shop", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "* * * * *", Command: "  "}}},
		"bad slug":     {Slug: "../x"},
	} {
		if p.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// TestCronReal installs, runs and reads cron jobs for a real site user:
//
//	SKPANEL_TEST_SITE=<slug> go test -run TestCronReal ./internal/agent/  (as root)
func TestCronReal(t *testing.T) {
	slug := os.Getenv("SKPANEL_TEST_SITE")
	if slug == "" || os.Geteuid() != 0 {
		t.Skip("needs root and SKPANEL_TEST_SITE")
	}
	w := &WebStack{OS: testOS}
	ctx := context.Background()
	user := "s_" + slug
	jobs := []agentproto.CronJob{{ID: 41, Schedule: "*/10 * * * *", Command: "echo 100% done"}}
	if err := w.SetCron(ctx, agentproto.CronSetParams{Slug: slug, Jobs: jobs}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("crontab", "-u", user, "-l").CombinedOutput()
	if err != nil || !strings.Contains(string(out), `echo 100\% done`) {
		t.Fatalf("crontab -l: %s %v", out, err)
	}

	res, err := w.RunCron(ctx, agentproto.CronRunParams{Slug: slug, Command: "id -un; pwd; cat /etc/shadow; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 3 || !strings.Contains(res.Output, user) || !strings.Contains(res.Output, "/public") || !strings.Contains(res.Output, "Permission denied") {
		t.Fatalf("run: %+v", res)
	}

	// The log is read only when it is a plain file the site user owns.
	logPath := "/home/" + user + "/logs/cron-41.log"
	os.Remove(logPath)
	if _, err := w.RunCron(ctx, agentproto.CronRunParams{Slug: slug, Command: `bash -c 'echo hi > ` + logPath + `'`}); err != nil {
		t.Fatal(err)
	}
	lg, err := w.CronLog(ctx, agentproto.CronLogParams{Slug: slug, ID: 41})
	if err != nil || strings.TrimSpace(lg.Output) != "hi" || lg.Modified == 0 {
		t.Fatalf("log: %+v %v", lg, err)
	}
	os.Remove(logPath)
	if err := os.Symlink("/etc/shadow", logPath); err != nil {
		t.Fatal(err)
	}
	lg, _ = w.CronLog(ctx, agentproto.CronLogParams{Slug: slug, ID: 41})
	if strings.Contains(lg.Output, "root:") {
		t.Fatal("followed a symlink to /etc/shadow")
	}
	os.Remove(logPath)

	if err := w.SetCron(ctx, agentproto.CronSetParams{Slug: slug}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("crontab", "-u", user, "-l").CombinedOutput(); err == nil {
		t.Fatalf("crontab still present: %s", out)
	}
}
