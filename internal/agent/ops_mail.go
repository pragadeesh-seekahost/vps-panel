package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const (
	spaceMailRelay uint64 = 50 << 20
	mailLogLines          = 60000
	mailLogEmails         = 5000
)

// The lines that follow an email from the moment Postfix takes it to the last delivery attempt.
var mailIdents = []string{"postfix/pickup", "postfix/smtpd", "postfix/cleanup", "postfix/qmgr", "postfix/smtp", "postfix/error", "postfix/discard"}

type MailOps struct {
	Stack    *WebStack
	Journal  *Journal
	Hostname func() (string, error)

	mu sync.Mutex
}

func (m *MailOps) installed(ctx context.Context) bool {
	pkg := m.Stack.OS.MainPackage(platform.CompMailRelay)
	return m.Stack.packages(ctx, pkg)[pkg].Installed
}

func (m *MailOps) unit() string { return m.Stack.OS.Services.Mail }

func (m *MailOps) Status(ctx context.Context) agentproto.MailStatus {
	st := agentproto.MailStatus{Installed: m.installed(ctx)}
	if !st.Installed {
		return st
	}
	if b, err := os.ReadFile(m.Stack.path(relay.MainCF)); err == nil {
		st.Foreign = !bytes.HasPrefix(b, []byte(relay.ManagedMark))
	}
	st.Running = m.running(ctx)
	if st.Running {
		st.Waiting = m.waiting(ctx)
	}
	return st
}

// waiting counts emails in the queue; postqueue prints one JSON object per email.
func (m *MailOps) waiting(ctx context.Context) int {
	out, err := m.Stack.run(ctx, "postqueue", "-j")
	if err != nil {
		return 0
	}
	n := 0
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		if bytes.HasPrefix(line, []byte("{")) {
			n++
		}
	}
	return n
}

func (m *MailOps) Install(ctx context.Context) (agentproto.CommandOutput, error) {
	w := m.Stack
	if err := w.requireFree("/", spaceMailRelay, "install the mail relay"); err != nil {
		return agentproto.CommandOutput{}, err
	}
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := logStep(&log, 4000)
	pm := w.pkgs()
	err := pm.Preseed(ctx, step, w.OS.Preseed(platform.CompMailRelay))
	if err == nil {
		err = pm.Refresh(ctx, step)
	}
	if err == nil {
		err = pm.Install(ctx, step, w.OS.Packages(platform.CompMailRelay)...)
	}
	return agentproto.CommandOutput{Output: log.String(), Failed: err != nil}, err
}

func (m *MailOps) mailName() string {
	host := m.Hostname
	if host == nil {
		host = os.Hostname
	}
	name, _ := host()
	return relay.MailName(name)
}

// Apply writes the configuration for p.Relay (nil turns website email off), checks it with
// Postfix and restarts it. A configuration Postfix rejects, or that it does not start with, is
// rolled back and Postfix restarted on the previous one. When nothing changed and Postfix is
// running, as on each start of the panel, it is left running.
func (m *MailOps) Apply(ctx context.Context, p agentproto.MailApplyParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.installed(ctx) {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "the mail relay is not installed yet"}
	}
	if p.Relay != nil {
		if err := m.clearSiteNames(ctx); err != nil {
			return err
		}
	}
	files := relay.Render(p.Relay, m.mailName())
	txn := &fileTxn{root: m.Stack.Root}
	changed, err := writeMailFiles(txn, files)
	if err != nil {
		_ = txn.Rollback()
		return err
	}
	if !changed && m.running(ctx) {
		return nil
	}
	if err := m.restart(ctx); err != nil {
		if rerr := txn.Rollback(); rerr == nil {
			_ = m.restart(ctx)
		}
		return err
	}
	if p.Relay != nil {
		_, _ = m.Stack.run(ctx, "postqueue", "-f")
	}
	return nil
}

// writeMailFiles writes the configuration and removes the managed files it has no use for, and
// says whether any of them changed.
func writeMailFiles(txn *fileTxn, files []relay.File) (bool, error) {
	keep, changed := map[string]bool{}, false
	for _, f := range files {
		keep[f.Path] = true
		c, err := txn.Write(f.Path, f.Data, f.Mode)
		if err != nil {
			return false, err
		}
		changed = changed || c
	}
	for _, path := range relay.Managed {
		if !keep[path] {
			c, err := txn.Remove(path)
			if err != nil {
				return false, err
			}
			changed = changed || c
		}
	}
	return changed, nil
}

func (m *MailOps) running(ctx context.Context) bool {
	_, err := m.Stack.run(ctx, "systemctl", "is-active", "--quiet", m.unit())
	return err == nil
}

func (m *MailOps) restart(ctx context.Context) error {
	w := m.Stack
	if out, err := w.run(ctx, "postfix", "check"); err != nil {
		return cmdError("checking the mail relay's settings", out, err)
	}
	if out, err := w.run(ctx, "systemctl", "enable", m.unit()); err != nil {
		return cmdError("enabling the mail relay", out, err)
	}
	if out, err := w.run(ctx, "systemctl", "restart", m.unit()); err != nil {
		return cmdError("restarting the mail relay", out, err)
	}
	if out, err := w.run(ctx, "systemctl", "is-active", m.unit()); err != nil {
		return cmdError("starting the mail relay", out, err)
	}
	return nil
}

type mailLogParams agentproto.MailLogParams

func (p mailLogParams) Validate() error {
	if p.Days < 1 || p.Days > 14 {
		return errors.New("days must be 1-14")
	}
	return nil
}

func (m *MailOps) Log(ctx context.Context, p agentproto.MailLogParams) (agentproto.MailLogResult, error) {
	args := []string{"--no-pager", "--output=json", "--since=-" + strconv.Itoa(p.Days) + "d", "--lines=" + strconv.Itoa(mailLogLines)}
	for _, id := range mailIdents {
		args = append(args, "--identifier="+id)
	}
	j := m.Journal
	if j == nil {
		j = &Journal{}
	}
	res, err := j.query(ctx, args, mailLogLines)
	if err != nil {
		return agentproto.MailLogResult{}, err
	}
	lines := make([]relay.Line, 0, len(res.Entries))
	for _, e := range res.Entries {
		lines = append(lines, relay.Line{Time: time.UnixMilli(e.Time), Ident: e.Ident, Text: e.Message})
	}
	emails := relay.Parse(lines)
	if len(emails) > mailLogEmails {
		emails = emails[:mailLogEmails]
	}
	users := m.users()
	out := agentproto.MailLogResult{Emails: make([]agentproto.MailEmail, 0, len(emails))}
	for _, e := range emails {
		out.Emails = append(out.Emails, agentproto.MailEmail{QueueID: e.QueueID, Time: e.Time, User: users[e.UID], MessageID: e.MessageID,
			Subject: e.Subject, To: e.To, Status: e.Status, Reason: e.Reason, Detail: e.Detail, Updated: e.Updated})
	}
	return out, nil
}

// users maps uids to account names from /etc/passwd.
func (m *MailOps) users() map[int]string {
	out := map[int]string{}
	for _, fields := range m.passwd() {
		if uid, err := strconv.Atoi(fields[2]); err == nil {
			out[uid] = fields[0]
		}
	}
	return out
}

// passwd is /etc/passwd's entries, each split into its fields.
func (m *MailOps) passwd() [][]string {
	f, err := os.Open(m.Stack.path("/etc/passwd"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fields := strings.Split(sc.Text(), ":"); len(fields) >= 7 {
			out = append(out, fields)
		}
	}
	return out
}

// oldSiteName is the full name site users were once created with. Postfix puts a sender's full
// name in the From line of an email that has none, so recipients would see it.
const oldSiteName = "skpanel site"

func (m *MailOps) clearSiteNames(ctx context.Context) error {
	for _, fields := range m.passwd() {
		if fields[4] == oldSiteName && strings.HasPrefix(fields[0], stack.SystemUser("")) {
			if out, err := m.Stack.run(ctx, "usermod", "--comment", "", fields[0]); err != nil {
				return cmdError("clearing the full name of "+fields[0], out, err)
			}
		}
	}
	return nil
}

var mailTestID = regexp.MustCompile(`^` + relay.TestPrefix + `[0-9a-f]{16}$`)

type mailTestParams agentproto.MailTestParams

func (p mailTestParams) Validate() error {
	if err := relay.ValidAddress(p.To); err != nil {
		return err
	}
	if !mailTestID.MatchString(p.ID) {
		return errors.New("invalid test email id")
	}
	return nil
}

// Test hands Postfix a short email to p.To, the way a website's sendmail call does. The From
// header is left to Postfix, which gives it the send-from address.
func (m *MailOps) Test(ctx context.Context, p agentproto.MailTestParams) error {
	msg := fmt.Sprintf("To: %s\r\nSubject: Test email from your server\r\nMessage-ID: <%s@%s>\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		p.To, p.ID, m.mailName(), time.Now().Format(time.RFC1123Z), relay.TestBody)
	out, err := m.Stack.proc(ctx, Proc{Name: "/usr/sbin/sendmail", Args: []string{"-i", "--", p.To}, Stdin: strings.NewReader(msg), UID: -1})
	if err != nil {
		return cmdError("handing the test email to the mail relay", out, err)
	}
	return nil
}

func (m *MailOps) Retry(ctx context.Context) error {
	if out, err := m.Stack.run(ctx, "postqueue", "-f"); err != nil {
		return cmdError("retrying waiting emails", out, err)
	}
	return nil
}

func registerMailOps(s *Server, m *MailOps) {
	s.Register(Op{Name: agentproto.OpMailStatus, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.MailStatus, error) {
		return m.Status(ctx), nil
	})})
	s.Register(Op{Name: agentproto.OpMailInstall, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.CommandOutput, error) {
		return m.Install(ctx)
	})})
	s.Register(Op{Name: agentproto.OpMailApply, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p mailApplyParams) (struct{}, error) {
		return struct{}{}, m.Apply(ctx, agentproto.MailApplyParams(p))
	})})
	s.Register(Op{Name: agentproto.OpMailLog, Timeout: time.Minute, Handle: Typed(func(ctx context.Context, p mailLogParams) (agentproto.MailLogResult, error) {
		return m.Log(ctx, agentproto.MailLogParams(p))
	})})
	s.Register(Op{Name: agentproto.OpMailTest, Handle: Typed(func(ctx context.Context, p mailTestParams) (struct{}, error) {
		return struct{}{}, m.Test(ctx, agentproto.MailTestParams(p))
	})})
	s.Register(Op{Name: agentproto.OpMailRetry, Handle: Typed(func(ctx context.Context, _ NoParams) (struct{}, error) {
		return struct{}{}, m.Retry(ctx)
	})})
}

type mailApplyParams agentproto.MailApplyParams

func (p mailApplyParams) Validate() error {
	if p.Relay == nil {
		return nil
	}
	if *p.Relay != relay.Normalize(*p.Relay) {
		return errors.New("relay settings are not normalized")
	}
	return relay.Validate(*p.Relay)
}
