package main

import (
	"fmt"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The test email service run.sh starts (test/integration/smtpserver).
const (
	ciMailHost = "smtp.ci-test.example"
	ciMailUser = "ci-user@ci-test.example"
	ciMailPass = "ci mail:pass 1"
	ciMailFrom = "noreply@ci-test.example"
)

type mailStatus struct {
	Enabled  bool `json:"enabled"`
	Settings *struct {
		Host     string `json:"host"`
		Password string `json:"password"`
	} `json:"settings"`
	Server struct {
		Installed bool `json:"installed"`
		Running   bool `json:"running"`
		Waiting   int  `json:"waiting"`
	} `json:"server"`
}

type mailEmail struct {
	Source  string `json:"source"`
	Site    string `json:"site"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
}

type mailLog struct {
	Emails []mailEmail `json:"emails"`
	Day    struct {
		Sent, Waiting, Failed int
	} `json:"day"`
	BySite []struct {
		Site string `json:"site"`
	} `json:"by_site"`
}

func getMail(c *client) mailStatus {
	var st mailStatus
	code, err := c.do("GET", "/api/v1/mail", nil, &st)
	expect(err == nil && code == 200, "website email: %d %v", code, err)
	return st
}

func mailSettings(port int, security, pass, from string) map[string]any {
	return map[string]any{"host": ciMailHost, "port": port, "security": security, "username": ciMailUser, "password": pass, "from": from}
}

// refused checks that settings the email service does not accept are refused before anything
// on the server changes.
func refused(c *client, body map[string]any, want string) {
	var e struct{ Error struct{ Message string } }
	code, err := c.do("PUT", "/api/v1/mail", body, &e)
	expect(err == nil && code == 422 && strings.Contains(e.Error.Message, want), "bad settings: %d %v %q, want %q", code, err, e.Error.Message, want)
}

// siteMail turns website email on, sends every kind of email, retries one that waited, turns
// website email off and on again, and leaves it on for the steps after it.
func siteMail(c *client, domain, mailDir, busy string) error {
	mailTurnOn(c)
	s := findSite(c, domain)
	expect(s.ID != 0, "site %s not found", domain)
	defer os.Remove(writeMailScript(s.Slug))
	for _, to := range []string{"anna@mail.example", "reject-me@mail.example", "later-me@mail.example"} {
		siteSends(domain, to)
	}
	err := smtp.SendMail("127.0.0.1:25", nil, "app@ci-test.example", []string{"app-user@mail.example"}, []byte("Subject: From the app\r\n\r\nhello\r\n"))
	expect(err == nil, "app email over SMTP on the loopback: %v", err)
	code, err := c.do("POST", "/api/v1/mail/test", map[string]string{"to": "owner@mail.example"}, nil)
	expect(err == nil && code == 204, "test email: %d %v", code, err)

	l := waitMailLog(c, func(l mailLog) bool {
		return len(l.Emails) >= 5 && l.Day.Sent >= 3 && l.Day.Failed >= 1 && l.Day.Waiting >= 1
	})
	checkMailLog(l, domain)
	checkDelivered(mailDir)
	fmt.Println("ok: website, app and test emails sent; a refused address failed and a busy one waits, in plain words")
	mailRetry(c, busy)
	mailOffAndOn(c, domain)
	return nil
}

// mailTurnOn refuses a wrong login and an unverified sender without changing the server, then
// turns website email on and changes its settings while it is on.
func mailTurnOn(c *client) {
	st := getMail(c)
	expect(!st.Enabled && st.Settings == nil, "website email on before it was set up: %+v", st)
	refused(c, mailSettings(2587, "starttls", "wrong password", ciMailFrom), "refused the username or password")
	refused(c, mailSettings(2587, "starttls", ciMailPass, "unverified@ci-test.example"), "refused the send-from address")
	st = getMail(c)
	expect(!st.Server.Installed && st.Settings == nil, "refused settings changed the server: %+v", st)

	runJob(c, "PUT", "/api/v1/mail", mailSettings(2465, "tls", ciMailPass, ciMailFrom))
	runJob(c, "PUT", "/api/v1/mail", mailSettings(2587, "starttls", "", ciMailFrom))
	st = getMail(c)
	expect(st.Enabled && st.Server.Running && st.Settings != nil && st.Settings.Password == "", "website email after turning on: %+v", st)
	relayLocked()
	fmt.Println("ok: website email turned on after the panel signed in; wrong logins and senders refused first")
}

func siteSends(domain, to string) {
	code, body := fetchSite(domain, "/ci-mail.php?to="+to)
	expect(code == 200 && body == "queued", "PHP mail() to %s: %d %q", to, code, body)
}

// mailRetry retries while the busy address still refuses, then once it takes email again: the
// waiting email goes out at once, not at the mail relay's next round minutes later.
func mailRetry(c *client, busy string) {
	code, err := c.do("POST", "/api/v1/mail/retry", nil, nil)
	expect(err == nil && code == 204, "retry: %d %v", code, err)
	expect(getMail(c).Server.Waiting >= 1, "the waiting email is not in the queue")
	expect(os.Remove(busy) == nil, "let the busy address take email")
	code, err = c.do("POST", "/api/v1/mail/retry", nil, nil)
	expect(err == nil && code == 204, "retry: %d %v", code, err)
	waitMailLog(c, func(l mailLog) bool { return hasEmail(l, "later-me@mail.example", "sent", "") })
	expect(getMail(c).Server.Waiting == 0, "an email still waits after it was sent")
	fmt.Println("ok: Retry sends a waiting email as soon as the address takes email again")
}

// mailOffAndOn turns website email off, so emails are refused with a reason and the login leaves
// the server, then on again with the saved password, and an email goes out.
func mailOffAndOn(c *client, domain string) {
	code, err := c.do("POST", "/api/v1/mail/off", nil, nil)
	expect(err == nil && code == 204, "turn off: %d %v", code, err)
	siteSends(domain, "bob@mail.example")
	waitMailLog(c, func(l mailLog) bool { return hasEmail(l, "bob@mail.example", "failed", "Website email is turned off.") })
	_, err = os.Stat("/etc/postfix/skpanel_relay_auth")
	expect(os.IsNotExist(err), "the email service's login is kept on disk while off: %v", err)
	expect(!getMail(c).Enabled && getMail(c).Settings != nil, "settings forgotten when turned off")
	fmt.Println("ok: turned off, emails are refused with a reason and the login is removed from the server")

	runJob(c, "PUT", "/api/v1/mail", mailSettings(2587, "starttls", "", ciMailFrom))
	expect(getMail(c).Enabled, "website email did not turn on again")
	relayLocked()
	siteSends(domain, "carol@mail.example")
	waitMailLog(c, func(l mailLog) bool { return hasEmail(l, "carol@mail.example", "sent", "") })
	fmt.Println("ok: turned on again with the saved password, and websites' emails go out")
}

// mailFinal runs after the panel updates and the rollback: website email is still on and still
// sends. It stays on, so the support bundle is made with the email service's login on the server.
func mailFinal(c *client, domain string) error {
	st := getMail(c)
	expect(st.Enabled && st.Server.Running, "website email after the updates: %+v", st)
	defer os.Remove(writeMailScript(findSite(c, domain).Slug))
	siteSends(domain, "dave@mail.example")
	waitMailLog(c, func(l mailLog) bool { return hasEmail(l, "dave@mail.example", "sent", "") })
	fmt.Println("ok: website email stays on through panel updates and still sends")
	return nil
}

// relayLocked checks that only this server can hand Postfix an email and that the login file is root's alone.
func relayLocked() {
	out, err := exec.Command("ss", "-Hltn", "sport = :25").CombinedOutput()
	expect(err == nil && len(out) > 0, "nothing listens on port 25: %v %s", err, out)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		expect(len(f) >= 4 && (strings.HasPrefix(f[3], "127.") || strings.HasPrefix(f[3], "[::1]")), "port 25 open beyond the loopback: %s", line)
	}
	fi, err := os.Stat("/etc/postfix/skpanel_relay_auth")
	expect(err == nil && fi.Mode().Perm() == 0o600, "login file: %v %v", fi, err)
}

func writeMailScript(slug string) string {
	user := "s_" + slug
	path := filepath.Join("/home", user, "public", "ci-mail.php")
	php := "<?php echo mail($_GET['to'], 'Order 42 – confirmed', \"Thanks for your order.\") ? 'queued' : 'refused';\n"
	expect(os.WriteFile(path, []byte(php), 0o644) == nil, "write %s", path)
	out, err := exec.Command("chown", user+":"+user, path).CombinedOutput()
	expect(err == nil, "chown: %v %s", err, out)
	return path
}

func waitMailLog(c *client, done func(mailLog) bool) mailLog {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var l mailLog
		code, err := c.do("GET", "/api/v1/mail/log", nil, &l)
		expect(err == nil && code == 200, "email log: %d %v", code, err)
		if done(l) {
			return l
		}
		expect(time.Now().Before(deadline), "email log not as expected after 2 minutes: %+v", l)
		time.Sleep(3 * time.Second)
	}
}

func hasEmail(l mailLog, to, status, reason string) bool {
	for _, e := range l.Emails {
		if e.To == to && e.Status == status && strings.Contains(e.Reason, reason) {
			return true
		}
	}
	return false
}

func checkMailLog(l mailLog, domain string) {
	by := map[string]mailEmail{}
	for _, e := range l.Emails {
		by[e.To] = e
	}
	anna := by["anna@mail.example"]
	expect(anna.Status == "sent" && anna.Source == "site" && anna.Site == domain && anna.Subject == "Order 42 – confirmed", "website email: %+v", anna)
	expect(hasEmail(l, "reject-me@mail.example", "failed", "This address does not exist."), "refused address: %+v", by["reject-me@mail.example"])
	expect(hasEmail(l, "later-me@mail.example", "waiting", "try again later"), "busy address: %+v", by["later-me@mail.example"])
	expect(by["owner@mail.example"].Source == "test" && by["owner@mail.example"].Status == "sent", "test email: %+v", by["owner@mail.example"])
	expect(by["app-user@mail.example"].Source == "server" && by["app-user@mail.example"].Status == "sent", "app email: %+v", by["app-user@mail.example"])
	expect(len(l.BySite) == 1 && l.BySite[0].Site == domain, "by website: %+v", l.BySite)
}

// checkDelivered reads what the email service received: website emails carry the send-from address.
func checkDelivered(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.eml"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		expect(err == nil, "read %s: %v", f, err)
		if strings.Contains(string(b), "X-Envelope-To: anna@mail.example") {
			expect(strings.Contains(string(b), "X-Envelope-From: "+ciMailFrom+"\r\n") && strings.Contains(string(b), "\nFrom: "+ciMailFrom), "website email's sender:\n%s", b)
			return
		}
	}
	expect(false, "the email service did not receive the website's email (%d messages)", len(files))
}
