package relay

import (
	"strings"
	"testing"
	"time"
)

func good() Settings {
	return Settings{Host: "smtp-relay.brevo.com", Port: 587, Security: SecurityStartTLS, Username: "priya@example.com", Password: "pa ss:w0rd", From: "noreply@example.com"}
}

func TestValidate(t *testing.T) {
	if err := Validate(good()); err != nil {
		t.Fatalf("good settings refused: %v", err)
	}
	bad := map[string]func(*Settings){
		"no host":          func(s *Settings) { s.Host = "" },
		"bare host":        func(s *Settings) { s.Host = "localhost" },
		"IP host":          func(s *Settings) { s.Host = "192.0.2.1" },
		"host with space":  func(s *Settings) { s.Host = "smtp .example.com" },
		"port 0":           func(s *Settings) { s.Port = 0 },
		"port too high":    func(s *Settings) { s.Port = 70000 },
		"plain text":       func(s *Settings) { s.Security = "none" },
		"no username":      func(s *Settings) { s.Username = "" },
		"colon username":   func(s *Settings) { s.Username = "a:b" },
		"space username":   func(s *Settings) { s.Username = "a b" },
		"no password":      func(s *Settings) { s.Password = "" },
		"newline password": func(s *Settings) { s.Password = "abc\n[evil]:25 x:y" },
		"padded password":  func(s *Settings) { s.Password = " abc" },
		"no from":          func(s *Settings) { s.From = "" },
		"named from":       func(s *Settings) { s.From = "Shop <noreply@example.com>" },
		"regexp from":      func(s *Settings) { s.From = "no$1reply@example.com" },
		"from without tld": func(s *Settings) { s.From = "noreply@example" },
	}
	for name, change := range bad {
		s := good()
		change(&s)
		if Validate(s) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNormalize(t *testing.T) {
	s := Normalize(Settings{Host: " SMTP.Gmail.com ", Username: " me@x.com ", Password: " keep ", From: " No.Reply@Example.COM "})
	if s.Host != "smtp.gmail.com" || s.Username != "me@x.com" || s.Password != " keep " || s.From != "No.Reply@example.com" {
		t.Fatalf("normalized: %+v", s)
	}
}

func TestMailName(t *testing.T) {
	for in, want := range map[string]string{"vps1.seekahost.com": "vps1.seekahost.com", "Runner": "runner.localdomain", "vps1.": "vps1.localdomain", "bad_name": "localhost.localdomain"} {
		if got := MailName(in); got != want {
			t.Errorf("MailName(%q) = %q, want %q", in, got, want)
		}
	}
}

func files(fs []File) map[string]File {
	m := map[string]File{}
	for _, f := range fs {
		m[f.Path] = f
	}
	return m
}

func TestRenderOn(t *testing.T) {
	s := good()
	got := files(Render(&s, "vps1.example.net"))
	main := string(got[MainCF].Data)
	for _, want := range []string{"relayhost = [smtp-relay.brevo.com]:587\n", "smtp_tls_security_level = secure\n", "smtp_tls_wrappermode = no\n", "smtputf8_autodetect_classes = verify\n",
		"inet_interfaces = loopback-only\n", "myhostname = vps1.example.net\n", "local_transport = discard\n", "smtp_sasl_password_maps = texthash:" + AuthFile + "\n"} {
		if !strings.Contains(main, want) {
			t.Errorf("main.cf lacks %q", want)
		}
	}
	if strings.Contains(main, s.Password) || strings.Contains(main, "default_transport") {
		t.Error("main.cf holds the password or still refuses email")
	}
	if a := got[AuthFile]; string(a.Data) != "[smtp-relay.brevo.com]:587 priya@example.com:pa ss:w0rd\n" || a.Mode != 0o600 {
		t.Errorf("login file: %q %v", a.Data, a.Mode)
	}
	if snd := string(got[SenderFile].Data); snd != `/@(vps1\.example\.net|localhost)$/ noreply@example.com`+"\n" {
		t.Errorf("sender map: %q", snd)
	}
	s.Security, s.Port = SecurityTLS, 465
	if main := string(files(Render(&s, "h.example"))[MainCF].Data); !strings.Contains(main, "smtp_tls_wrappermode = yes\n") || !strings.Contains(main, "]:465\n") {
		t.Error("TLS from the first byte is not configured for port 465")
	}
}

func TestRenderOff(t *testing.T) {
	got := files(Render(nil, "h.example"))
	if _, ok := got[AuthFile]; ok {
		t.Error("a login file is kept while website email is off")
	}
	main := string(got[MainCF].Data)
	if !strings.Contains(main, "default_transport = error:"+TurnedOff+"\n") || strings.Contains(main, "relayhost") {
		t.Errorf("off main.cf:\n%s", main)
	}
}

// Lines as Postfix 3.8 logged them on Ubuntu 24.04, sending through the test email service.
const sample = `postfix/pickup|B71D413E0A4: uid=30035 from=<s_try>
postfix/cleanup|B71D413E0A4: info: header Subject: =?UTF-8?B?w5ZyZGVyIGNvbmZpcm1lZA==?= from local; from=<noreply@ci-test.example>
postfix/cleanup|B71D413E0A4: message-id=<20261225063204.B71D413E0A4@runner.localdomain>
postfix/qmgr|B71D413E0A4: from=<noreply@ci-test.example>, size=334, nrcpt=1 (queue active)
postfix/pickup|B8D7C13E0B2: uid=30035 from=<s_try>
postfix/cleanup|B8D7C13E0B2: info: header Subject: Contact form from local; from=<noreply@ci-test.example>
postfix/qmgr|B8D7C13E0B2: from=<noreply@ci-test.example>, size=339, nrcpt=1 (queue active)
postfix/pickup|BB2E513E0D7: uid=30035 from=<s_try>
postfix/qmgr|BB2E513E0D7: from=<noreply@ci-test.example>, size=338, nrcpt=1 (queue active)
postfix/pickup|BF3C513E0DA: uid=0 from=<root>
postfix/cleanup|BF3C513E0DA: info: header Subject: cron from local; from=<noreply@ci-test.example> to=<root@runner.localdomain>
postfix/discard|BF3C513E0DA: to=<root@runner.localdomain>, orig_to=<root>, relay=none, delay=0, delays=0/0/0/0, dsn=2.0.0, status=sent (runner.localdomain)
postfix/smtp|B71D413E0A4: to=<anna@mail.example>, relay=none, delay=0.04, delays=0.01/0.03/0/0, dsn=4.4.3, status=deferred (Host or domain name not found. Name service error for name=smtp.ci-test.example type=A: Host not found, try again)
postfix/smtpd|C0FFEE12345: client=localhost[127.0.0.1]
postfix/cleanup|C0FFEE12345: info: header Subject: From the app from localhost[127.0.0.1]; from=<app@example.com> to=<bob@mail.example> proto=ESMTP helo=<localhost>
postfix/smtp|B71D413E0A4: to=<anna@mail.example>, relay=smtp.ci-test.example[127.0.0.1]:2587, delay=24, delays=24/0.05/0.05/0, dsn=2.0.0, status=sent (250 2.0.0 ok: queued as 2)
postfix/smtp|B8D7C13E0B2: to=<reject-me@mail.example>, relay=smtp.ci-test.example[127.0.0.1]:2587, delay=24, delays=24/0.07/0.05/0, dsn=5.1.1, status=bounced (host smtp.ci-test.example[127.0.0.1] said: 550 5.1.1 <reject-me@mail.example>: Recipient address rejected: User unknown (in reply to RCPT TO command))
postfix/cleanup|9678913E0C5: message-id=<20261225063228.9678913E0C5@runner.localdomain>
postfix/bounce|B8D7C13E0B2: sender non-delivery notification: 9678913E0C5
postfix/qmgr|9678913E0C5: from=<>, size=2477, nrcpt=1 (queue active)
postfix/smtp|9678913E0C5: to=<noreply@ci-test.example>, relay=smtp.ci-test.example[127.0.0.1]:2587, delay=0.05, delays=0/0/0.05/0, dsn=2.0.0, status=sent (250 ok)
postfix/smtp|BB2E513E0D7: to=<later-me@mail.example>, relay=smtp.ci-test.example[127.0.0.1]:2587, delay=24, delays=24/0.08/0.05/0, dsn=4.3.0, status=deferred (host smtp.ci-test.example[127.0.0.1] said: 451 4.3.0 <later-me@mail.example>: Temporary failure, try again later (in reply to RCPT TO command))
postfix/smtp|D00D00D0001: to=<old@mail.example>, relay=none, delay=9, delays=9/0/0/0, dsn=4.4.1, status=deferred (connect to smtp.ci-test.example[127.0.0.1]:2587: Connection refused)
postfix/qmgr|D00D00D0001: from=<noreply@ci-test.example>, status=expired, returned to sender
postfix/smtp|warning: TLS library problem: something`

func sampleLines() []Line {
	start := time.Date(2026, 12, 25, 6, 32, 0, 0, time.UTC)
	var out []Line
	for i, l := range strings.Split(sample, "\n") {
		ident, text, _ := strings.Cut(l, "|")
		out = append(out, Line{Time: start.Add(time.Duration(i) * time.Second), Ident: ident, Text: text})
	}
	return out
}

func TestParse(t *testing.T) {
	got := Parse(sampleLines())
	by := map[string]Email{}
	for _, e := range got {
		by[e.To] = e
	}
	if len(got) != 5 {
		t.Fatalf("want 5 emails (no bounce notice, no root mail), got %d: %+v", len(got), got)
	}
	if e := by["anna@mail.example"]; e.Status != StatusSent || e.UID != 30035 || e.Subject != "Örder confirmed" || e.Reason != "" || e.MessageID != "20261225063204.B71D413E0A4@runner.localdomain" {
		t.Errorf("sent email: %+v", e)
	}
	if e := by["reject-me@mail.example"]; e.Status != StatusFailed || e.Reason != "This address does not exist." || e.Subject != "Contact form" {
		t.Errorf("refused address: %+v", e)
	}
	if e := by["later-me@mail.example"]; e.Status != StatusWaiting || e.Reason != "The receiving side asked to try again later." {
		t.Errorf("later: %+v", e)
	}
	if e := by["bob@mail.example"]; e.Status != StatusWaiting || e.UID != UIDLoopback || e.Subject != "From the app" {
		t.Errorf("app email not yet sent: %+v", e)
	}
	if e := by["old@mail.example"]; e.Status != StatusFailed || e.UID != UIDUnknown || !strings.HasPrefix(e.Reason, "Gave up after two days") {
		t.Errorf("expired email: %+v", e)
	}
	if !got[0].Time.After(got[len(got)-1].Time) {
		t.Error("not newest first")
	}
}

func TestExplain(t *testing.T) {
	for said, want := range map[string]string{
		"SASL authentication failed; server smtp.gmail.com[142.250.1.1] said: 535-5.7.8 Username and Password not accepted": "The email service refused the username or password.",
		"connect to smtp.gmail.com[142.250.1.1]:587: Connection timed out":                                                  "The email service could not be reached. Some server providers block outgoing email ports.",
		"delivery temporarily suspended: connect to smtp.x.com[192.0.2.1]:2525: Connection refused":                         "The email service refused the connection. Check its server name and port.",
		"Server certificate not verified": "The secure connection to the email service failed.",
		"host smtp.x.com[192.0.2.1] said: 553 5.7.1 Sender address rejected: not verified (in reply to MAIL FROM command)": "The email service refused the send-from address. It must be one your email service lets you send from.",
		"host smtp.x.com[192.0.2.1] said: 552 5.3.4 Message size exceeds fixed limit (in reply to end of DATA command)":    "The email is too large for the email service.",
		TurnedOff: "Website email is turned off.",
		"dial tcp: lookup smtp.nope.example: no such host":                                                     "The email service's server name was not found.",
		"dial tcp 192.0.2.1:587: i/o timeout":                                                                  "The email service could not be reached. Some server providers block outgoing email ports.",
		"login: 535 5.7.8 Authentication credentials invalid":                                                  "The email service refused the username or password.",
		"tls: failed to verify certificate: x509: certificate signed by unknown authority":                     "The secure connection to the email service failed.",
		"host smtp.x.com[192.0.2.1] said: 554 5.7.0 Your account is suspended (in reply to MAIL FROM command)": "The email service answered: 554 5.7.0 Your account is suspended",
	} {
		if got := Explain(said); got != want {
			t.Errorf("Explain(%q) = %q, want %q", said, got, want)
		}
	}
}
