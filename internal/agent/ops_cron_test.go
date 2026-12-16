package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func TestRenderCrontab(t *testing.T) {
	got := RenderCrontab("shopcom", []agentproto.CronJob{
		{ID: 7, Schedule: "*/5  * * * *", Command: "php wp-cron.php"},
		{ID: 9, Schedule: "@daily", Command: `date +%Y-%m-%d >> stamp.txt`},
	})
	want := `# Managed by skpanel: edit cron jobs in the panel. Changes here are overwritten.
SHELL=/bin/bash
PATH=/usr/local/bin:/usr/bin:/bin
MAILTO=""
BASH_ENV=/home/s_shopcom/.skpanel-app-env
*/5 * * * * ( cd public && eval 'php wp-cron.php' ) > logs/cron-7.log 2>&1; echo "[exit $? at $(date '+\%F \%T')]" >> logs/cron-7.log
@daily ( cd public && eval 'date +'\%'Y-'\%'m-'\%'d >> stamp.txt' ) > logs/cron-9.log 2>&1; echo "[exit $? at $(date '+\%F \%T')]" >> logs/cron-9.log
`
	if got != want {
		t.Errorf("crontab:\n%s\nwant:\n%s", got, want)
	}
}

// cronCommand reads a crontab command field the way cron(8) does before
// handing it to the shell: "\%" is a "%", any other "%" ends the command,
// and a backslash escapes the character after it.
func cronCommand(field string) (string, bool) {
	var b strings.Builder
	escaped := false
	for i := 0; i < len(field); i++ {
		c := field[i]
		switch {
		case escaped && c == '%':
			s := b.String()
			b.Reset()
			b.WriteString(s[:len(s)-1])
			b.WriteByte('%')
			escaped = false
			continue
		case escaped:
			escaped = false
		case c == '%':
			return b.String(), false
		case c == '\\':
			escaped = true
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

// shellWord reads one shell word made of '...' parts, backslash escapes and plain characters.
func shellWord(w string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(w); i++ {
		switch w[i] {
		case '\'':
			j := strings.IndexByte(w[i+1:], '\'')
			if j < 0 {
				return "", false
			}
			b.WriteString(w[i+1 : i+1+j])
			i += j + 1
		case '\\':
			if i+1 == len(w) {
				return "", false
			}
			i++
			b.WriteByte(w[i])
		case ' ', '\t', '"', '$', '`', ';', '&', '|', '(', ')', '<', '>':
			return "", false
		default:
			b.WriteByte(w[i])
		}
	}
	return b.String(), true
}

func FuzzCronLine(f *testing.F) {
	for _, c := range []string{"php wp-cron.php", `date +\%d`, "echo 100% done", `echo it's \\%`, `a\`, "%%'%\\'", "echo é"} {
		f.Add(c, int64(7))
	}
	f.Fuzz(func(t *testing.T, command string, id int64) {
		j := agentproto.CronJob{ID: id, Schedule: "@daily", Command: command}
		if (cronSetParams{Slug: "shop", Jobs: []agentproto.CronJob{j}}).Validate() != nil {
			return
		}
		line := cronLine(j)
		cmd, whole := cronCommand(line)
		if !whole || len(line) > maxCronLine {
			t.Fatalf("cron cuts %q at %q", line, cmd)
		}
		log := fmt.Sprintf("logs/cron-%d.log", id)
		head, tail := "( cd public && eval ", " ) > "+log+" 2>&1; echo \"[exit $? at $(date '+%F %T')]\" >> "+log
		word, ok := strings.CutPrefix(cmd, head)
		if ok {
			word, ok = strings.CutSuffix(word, tail)
		}
		if !ok {
			t.Fatalf("line %q", cmd)
		}
		if got, ok := shellWord(word); !ok || got != command {
			t.Fatalf("command %q reaches the shell as %q (%q)", command, got, word)
		}
	})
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
		"too long":     {Slug: "shop", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "* * * * *", Command: "echo " + strings.Repeat("%", 300)}}},
	} {
		if p.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// 1.0.0-beta.1 let the panel save commands up to 2000 characters; every one its crontab could hold
// (up to 862 characters) must still be accepted, or one old job blocks every cron change on its site.
func TestCronJobsThatRanBeforeStillFit(t *testing.T) {
	p := cronSetParams{Slug: "a", Jobs: []agentproto.CronJob{{ID: 1, Schedule: "0 3 * * *", Command: strings.Repeat("a", 862)}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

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
	if err != nil || !strings.Contains(string(out), `echo 100'\%' done`) {
		t.Fatalf("crontab -l: %s %v", out, err)
	}

	res, err := w.RunCron(ctx, agentproto.CronRunParams{Slug: slug, Command: "id -un; pwd; echo \"env $BASH_ENV\"; cat /etc/shadow; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 3 || !strings.Contains(res.Output, user) || !strings.Contains(res.Output, "/public") || !strings.Contains(res.Output, "env "+stack.SiteShellFile(slug)+"\n") || !strings.Contains(res.Output, "Permission denied") {
		t.Fatalf("run: %+v", res)
	}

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

func TestCrontabLinesRun(t *testing.T) {
	cases := []struct{ cmd, want string }{
		{"echo hi # a note", "hi\n"},
		{"echo started; sleep 0 &", "started\n"},
		{`echo "it's 50%"`, "it's 50%\n"},
		{`echo "$(date +\%Y)" | tr -d 0-9`, "\n"},
		{`echo 'a\'%b`, "a\\%b\n"},
		{"exit 3", ""},
		{"echo $RUNTIME", "loaded\n"},
	}
	for i, c := range cases {
		home := t.TempDir()
		for _, d := range []string{"public", "logs"} {
			if err := os.Mkdir(filepath.Join(home, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		mustWrite(t, filepath.Join(home, ".env"), "export RUNTIME=loaded\n")
		line, _ := cronCommand(cronLine(agentproto.CronJob{ID: int64(i + 1), Command: c.cmd}))
		run := exec.Command("/bin/bash", "-c", line)
		run.Dir = home
		run.Env = []string{"PATH=/usr/bin:/bin", "BASH_ENV=" + filepath.Join(home, ".env")}
		if out, err := run.CombinedOutput(); err != nil {
			t.Fatalf("%q: %v %s", c.cmd, err, out)
		}
		log, err := os.ReadFile(filepath.Join(home, "logs", fmt.Sprintf("cron-%d.log", i+1)))
		if err != nil {
			t.Fatalf("%q: %v", c.cmd, err)
		}
		got, exit, _ := strings.Cut(string(log), "[exit ")
		code := "0"
		if c.cmd == "exit 3" {
			code = "3"
		}
		if got != c.want || !strings.HasPrefix(exit, code+" at ") {
			t.Errorf("%q: log %q", c.cmd, log)
		}
	}
}
