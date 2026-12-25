package relay

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// The files the panel manages in Postfix's directory. Postfix's own master.cf is left as the
// package installed it.
const (
	MainCF     = "/etc/postfix/main.cf"
	AuthFile   = "/etc/postfix/skpanel_relay_auth"
	SenderFile = "/etc/postfix/skpanel_sender"
	HeaderFile = "/etc/postfix/skpanel_headers"
	CAFile     = "/etc/ssl/certs/ca-certificates.crt"
)

// ManagedMark starts every main.cf the panel writes; any other is the owner's own.
const ManagedMark = "# Managed by skpanel"

// Managed is every file Render may return.
var Managed = []string{MainCF, AuthFile, SenderFile, HeaderFile}

// TestPrefix starts the Message-ID of a test email, so the log can tell it from a website's.
const TestPrefix = "skpanel-test-"

const TestBody = "This test email was sent by your server's control panel, through the email service set up under Website email. If you can read it, websites on this server can send email."

// TurnedOff is what an email sent while website email is off is answered with, so the log says why.
const TurnedOff = "Website email is turned off in the panel"

type File struct {
	Path string
	Data []byte
	Mode fs.FileMode
}

// MailName is the name Postfix greets the email service with and gives this server's own
// accounts (root, the website users) as their domain. A host name without a domain gets
// .localdomain, as Postfix needs a dotted name.
func MailName(hostname string) string {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostname), "."))
	if validHost(h) == nil {
		return h
	}
	if first, _, _ := strings.Cut(h, "."); hostLabel.MatchString(first) {
		return first + ".localdomain"
	}
	return "localhost.localdomain"
}

// Render returns the files that make Postfix send through s, or, with s nil, the files that keep
// Postfix answering every email with TurnedOff. Files it does not return are to be removed.
// mailName comes from MailName.
func Render(s *Settings, mailName string) []File {
	var b strings.Builder
	b.WriteString(header(s))
	b.WriteString(fmt.Sprintf(baseCF, mailName, HeaderFile))
	files := []File{{Path: HeaderFile, Data: []byte("/^Subject:/ INFO\n"), Mode: 0o644}}
	if s == nil {
		b.WriteString("default_transport = error:" + TurnedOff + "\n")
		return append(files, File{Path: MainCF, Data: []byte(b.String()), Mode: 0o644})
	}
	wrapper := "no"
	if s.Security == SecurityTLS {
		wrapper = "yes"
	}
	next := fmt.Sprintf("[%s]:%d", s.Host, s.Port)
	b.WriteString(fmt.Sprintf(relayCF, next, AuthFile, wrapper, CAFile, SenderFile))
	// One login line: Postfix's maps split the key from the value at the first space, and the
	// value is the rest of the line, so a password may hold spaces and colons. Validate keeps
	// newlines out of both.
	auth := next + " " + s.Username + ":" + s.Password + "\n"
	sender := fmt.Sprintf("/@(%s|localhost)$/ %s\n", regexp.QuoteMeta(mailName), s.From)
	return append(files,
		File{Path: MainCF, Data: []byte(b.String()), Mode: 0o644},
		File{Path: AuthFile, Data: []byte(auth), Mode: 0o600},
		File{Path: SenderFile, Data: []byte(sender), Mode: 0o644},
	)
}

func header(s *Settings) string {
	if s == nil {
		return ManagedMark + ": website email is turned off. Changes here are overwritten.\n"
	}
	return ManagedMark + ": website email goes out through " + s.Host + ". Changes here are overwritten.\n"
}

// Only this server can hand Postfix an email (port 25 on the loopback, or the sendmail command),
// and nothing is delivered here: mail for this server's own accounts is discarded, as it was
// before Postfix was installed. Emails that cannot go out yet are retried for two days.
//
// Postfix marks an email handed to sendmail (PHP's mail()) whose subject or names have
// non-English letters as needing SMTPUTF8, which many email services do not offer, and bounces
// it. Only address checks are marked, so such emails go out as 8-bit email, which every service
// takes. SMTPUTF8 itself stays on: without it Postfix logs those letters as "?".
const baseCF = `compatibility_level = 3.6
myhostname = %s
myorigin = $myhostname
mydestination = $myhostname, localhost
local_transport = discard
local_recipient_maps =
alias_maps =
alias_database =
inet_interfaces = loopback-only
inet_protocols = all
mynetworks = 127.0.0.0/8 [::1]/128
smtpd_relay_restrictions = permit_mynetworks, reject
smtpd_recipient_restrictions = permit_mynetworks, reject
smtpd_banner = $myhostname ESMTP
disable_vrfy_command = yes
biff = no
append_dot_mydomain = no
readme_directory = no
message_size_limit = 26214400
maximal_queue_lifetime = 2d
bounce_queue_lifetime = 2d
header_checks = regexp:%s
smtputf8_autodetect_classes = verify
`

// Postfix looks the email service up in DNS only; "native" also asks the system, so a name pinned
// in /etc/hosts works as it does for every other program. The email service's certificate must be
// valid for its name (security level "secure"), so the login is never sent to a server that only
// pretends to be it. Senders on this server's own
// domain (a website's user, root) are given the send-from address, so the service accepts them
// and undelivered-email notices reach a real mailbox.
const relayCF = `relayhost = %s
smtp_host_lookup = dns, native
smtp_sasl_auth_enable = yes
smtp_sasl_password_maps = texthash:%s
smtp_sasl_security_options = noanonymous
smtp_sasl_tls_security_options = noanonymous
smtp_tls_security_level = secure
smtp_tls_wrappermode = %s
smtp_tls_CAfile = %s
smtp_tls_mandatory_protocols = >=TLSv1.2
smtp_tls_loglevel = 1
sender_canonical_classes = envelope_sender, header_sender
sender_canonical_maps = regexp:%s
`
