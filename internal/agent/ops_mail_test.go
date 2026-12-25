package agent

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
)

func newMailOps(t *testing.T) (*MailOps, *fakeSystem) {
	w, fs := newTestStack(t)
	fs.out["dpkg-query"] = "postfix|ii |3.8.6-1build2\n"
	return &MailOps{Stack: w, Hostname: func() (string, error) { return "vps1", nil }}, fs
}

func testRelay() *agentproto.MailRelay {
	return &agentproto.MailRelay{Host: "smtp-relay.brevo.com", Port: 587, Security: relay.SecurityStartTLS, Username: "me@example.com", Password: "secret pw", From: "noreply@example.com"}
}

func readRoot(t *testing.T, w *WebStack, path string) (string, os.FileMode) {
	t.Helper()
	st, err := os.Stat(w.path(path))
	if err != nil {
		return "", 0
	}
	b, _ := os.ReadFile(w.path(path))
	return string(b), st.Mode().Perm()
}

func TestMailApply(t *testing.T) {
	m, fs := newMailOps(t)
	ctx := context.Background()
	mustWrite(t, m.Stack.path("/etc/passwd"), "root:x:0:0:root:/root:/bin/bash\n"+
		"s_shop:x:30035:30035:skpanel site:/home/s_shop:/usr/sbin/nologin\n"+
		"s_blog:x:30036:30036::/home/s_blog:/usr/sbin/nologin\n"+
		"anna:x:1000:1000:skpanel site:/home/anna:/bin/bash\n")
	if err := m.Apply(ctx, agentproto.MailApplyParams{Relay: testRelay()}); err != nil {
		t.Fatal(err)
	}
	main, _ := readRoot(t, m.Stack, relay.MainCF)
	if !strings.HasPrefix(main, relay.ManagedMark) || !strings.Contains(main, "myhostname = vps1.localdomain\n") || !strings.Contains(main, "relayhost = [smtp-relay.brevo.com]:587\n") {
		t.Fatalf("main.cf:\n%s", main)
	}
	if auth, mode := readRoot(t, m.Stack, relay.AuthFile); mode != 0o600 || !strings.Contains(auth, "me@example.com:secret pw") {
		t.Fatalf("login file %v: %q", mode, auth)
	}
	// Only site users lose the old full name Postfix would put in their emails' From line.
	if !fs.ran("usermod --comment  s_shop") || fs.ran("usermod --comment  s_blog") || fs.ran("usermod --comment  anna") {
		t.Fatalf("full names: %v", fs.cmds)
	}
	want := []string{"postfix check", "systemctl enable postfix@-.service", "systemctl restart postfix@-.service", "systemctl is-active postfix@-.service", "postqueue -f"}
	for _, c := range want {
		if !fs.ran(c) {
			t.Fatalf("did not run %q: %v", c, fs.cmds)
		}
	}

	if err := m.Apply(ctx, agentproto.MailApplyParams{}); err != nil {
		t.Fatal(err)
	}
	if main, _ := readRoot(t, m.Stack, relay.MainCF); !strings.Contains(main, "default_transport = error:"+relay.TurnedOff) {
		t.Fatalf("off main.cf:\n%s", main)
	}
	for _, gone := range []string{relay.AuthFile, relay.SenderFile} {
		if _, err := os.Stat(m.Stack.path(gone)); !os.IsNotExist(err) {
			t.Errorf("%s kept while off", gone)
		}
	}
}

// Settings Postfix refuses, or does not start with, leave the previous ones in place and running.
func TestMailApplyRollsBack(t *testing.T) {
	m, fs := newMailOps(t)
	ctx := context.Background()
	if err := m.Apply(ctx, agentproto.MailApplyParams{}); err != nil {
		t.Fatal(err)
	}
	before, _ := readRoot(t, m.Stack, relay.MainCF)
	fs.cmds = nil
	fs.fail["systemctl is-active postfix@-.service"] = "failed"
	if err := m.Apply(ctx, agentproto.MailApplyParams{Relay: testRelay()}); err == nil || !strings.Contains(err.Error(), "starting the mail relay") {
		t.Fatalf("err = %v", err)
	}
	if after, _ := readRoot(t, m.Stack, relay.MainCF); after != before {
		t.Fatalf("not rolled back:\n%s", after)
	}
	if _, err := os.Stat(m.Stack.path(relay.AuthFile)); !os.IsNotExist(err) {
		t.Fatal("login file left after the rollback")
	}
	restarts := 0
	for _, c := range fs.cmds {
		if strings.HasPrefix(c, "systemctl restart postfix") {
			restarts++
		}
	}
	if restarts != 2 || fs.ran("postqueue -f") {
		t.Fatalf("want a restart on the previous settings and no flush: %v", fs.cmds)
	}
}

func TestMailApplyNeedsPostfix(t *testing.T) {
	m, fs := newMailOps(t)
	delete(fs.out, "dpkg-query")
	if err := m.Apply(context.Background(), agentproto.MailApplyParams{}); err == nil {
		t.Fatal("applied without Postfix")
	}
	if len(fs.cmds) > 1 {
		t.Fatalf("ran %v", fs.cmds)
	}
}

func TestMailStatus(t *testing.T) {
	m, fs := newMailOps(t)
	ctx := context.Background()
	mustWrite(t, m.Stack.path(relay.MainCF), "# the owner's own\nrelayhost = x\n")
	fs.out["postqueue -j"] = `{"queue_name":"deferred"}` + "\n" + `{"queue_name":"active"}` + "\n"
	st := m.Status(ctx)
	if !st.Installed || !st.Foreign || !st.Running || st.Waiting != 2 {
		t.Fatalf("status %+v", st)
	}
	fs.fail["systemctl is-active"] = "inactive"
	if err := m.Apply(ctx, agentproto.MailApplyParams{}); err == nil {
		t.Fatal("started while systemd says it is not running")
	}
	delete(fs.fail, "systemctl is-active")
	if err := m.Apply(ctx, agentproto.MailApplyParams{}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(ctx); st.Foreign {
		t.Fatal("the panel's own configuration reported as foreign")
	}
}

func journalLine(ident, msg string, us int64) string {
	b, _ := json.Marshal(map[string]string{"SYSLOG_IDENTIFIER": ident, "MESSAGE": msg, "__REALTIME_TIMESTAMP": strconv.FormatInt(us, 10)})
	return string(b)
}

func TestMailLog(t *testing.T) {
	m, _ := newMailOps(t)
	mustWrite(t, m.Stack.path("/etc/passwd"), "root:x:0:0::/root:/bin/bash\ns_shop:x:30035:30035::/home/s_shop:/usr/sbin/nologin\n")
	var args []string
	m.Journal = &Journal{Run: func(_ context.Context, _ string, a ...string) ([]byte, error) {
		args = a
		return []byte(strings.Join([]string{
			journalLine("postfix/pickup", "B71D413E0A4: uid=30035 from=<s_shop>", 1_766_644_324_000_000),
			journalLine("postfix/cleanup", "B71D413E0A4: info: header Subject: Order 1 from local; from=<noreply@example.com>", 1_766_644_324_100_000),
			journalLine("postfix/smtp", "B71D413E0A4: to=<anna@mail.example>, relay=smtp-relay.brevo.com[1.2.3.4]:587, delay=1, delays=0/0/0/1, dsn=2.0.0, status=sent (250 ok)", 1_766_644_325_000_000),
			journalLine("postfix/pickup", "C0FFEE12345: uid=0 from=<root>", 1_766_644_326_000_000),
			journalLine("postfix/smtp", "C0FFEE12345: to=<bob@mail.example>, relay=none, delay=1, delays=0/0/1/0, dsn=4.4.1, status=deferred (connect to smtp-relay.brevo.com[1.2.3.4]:587: Connection timed out)", 1_766_644_327_000_000),
		}, "\n") + "\n"), nil
	}}
	res, err := m.Log(context.Background(), agentproto.MailLogParams{Days: 7})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--since=-7d") || !strings.Contains(joined, "--identifier=postfix/smtp") || !strings.Contains(joined, "--output=json") {
		t.Fatalf("journalctl %s", joined)
	}
	if len(res.Emails) != 2 {
		t.Fatalf("emails %+v", res.Emails)
	}
	bob, anna := res.Emails[0], res.Emails[1]
	if anna.User != "s_shop" || anna.Status != relay.StatusSent || anna.Subject != "Order 1" || anna.Time.Unix() != 1_766_644_324 {
		t.Errorf("anna %+v", anna)
	}
	if bob.User != "root" || bob.Status != relay.StatusWaiting || !strings.Contains(bob.Reason, "could not be reached") {
		t.Errorf("bob %+v", bob)
	}
}

func TestMailTest(t *testing.T) {
	m, _ := newMailOps(t)
	var got Proc
	var body string
	m.Stack.Proc = func(_ context.Context, p Proc) ([]byte, error) {
		got = p
		b, _ := io.ReadAll(p.Stdin)
		body = string(b)
		return nil, nil
	}
	id := relay.TestPrefix + "0123456789abcdef"
	if err := m.Test(context.Background(), agentproto.MailTestParams{To: "me@example.com", ID: id}); err != nil {
		t.Fatal(err)
	}
	if got.Name != "/usr/sbin/sendmail" || strings.Join(got.Args, " ") != "-i -- me@example.com" || got.UID != -1 {
		t.Fatalf("proc %+v", got)
	}
	if !strings.Contains(body, "Message-ID: <"+id+"@vps1.localdomain>\r\n") || !strings.Contains(body, "To: me@example.com\r\n") || strings.Contains(body, "From:") {
		t.Fatalf("message:\n%s", body)
	}
}

func TestMailParams(t *testing.T) {
	r := testRelay()
	if err := (mailApplyParams{Relay: r}).Validate(); err != nil {
		t.Fatal(err)
	}
	if (mailApplyParams{}).Validate() != nil {
		t.Fatal("turning off refused")
	}
	upper := *r
	upper.Host = "SMTP.example.com"
	if (mailApplyParams{Relay: &upper}).Validate() == nil {
		t.Fatal("settings that are not normalized accepted")
	}
	for _, p := range []mailTestParams{{To: "me@example.com", ID: "x"}, {To: "me@example.com\nBcc: x@y.com", ID: relay.TestPrefix + "0123456789abcdef"}, {To: "-oQ/tmp@example.com", ID: "skpanel-test-zz"}} {
		if p.Validate() == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	for _, d := range []int{0, 15} {
		if (mailLogParams{Days: d}).Validate() == nil {
			t.Errorf("accepted %d days", d)
		}
	}
}

func TestMailRetry(t *testing.T) {
	m, fs := newMailOps(t)
	if err := m.Retry(context.Background()); err != nil || !fs.ran("postqueue -f") {
		t.Fatalf("retry: %v %v", err, fs.cmds)
	}
	fs.fail["postqueue -f"] = "postqueue: fatal: Queue report unavailable - mail system is down"
	if err := m.Retry(context.Background()); err == nil || !strings.Contains(err.Error(), "retrying waiting emails") {
		t.Fatalf("a failed retry: %v", err)
	}
}

// The panel applies the settings on each start: unchanged ones leave a running Postfix alone, so
// a panel update does not interrupt email, and start a stopped one.
func TestMailApplyUnchanged(t *testing.T) {
	m, fs := newMailOps(t)
	ctx := context.Background()
	if err := m.Apply(ctx, agentproto.MailApplyParams{Relay: testRelay()}); err != nil {
		t.Fatal(err)
	}
	fs.cmds = nil
	if err := m.Apply(ctx, agentproto.MailApplyParams{Relay: testRelay()}); err != nil || fs.ran("systemctl restart") {
		t.Fatalf("unchanged settings restarted Postfix: %v %v", err, fs.cmds)
	}
	fs.fail["systemctl is-active --quiet"] = "inactive"
	if err := m.Apply(ctx, agentproto.MailApplyParams{Relay: testRelay()}); err != nil || !fs.ran("systemctl restart postfix@-.service") {
		t.Fatalf("a stopped Postfix was not started: %v %v", err, fs.cmds)
	}
}
