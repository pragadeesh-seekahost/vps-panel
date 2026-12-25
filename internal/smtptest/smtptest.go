// Package smtptest is a throwaway email service for tests: it stands in for Gmail or Brevo as
// the service alerts and website email go out through.
//
// It accepts mail only after a sign-in with User and Pass, over STARTTLS or TLS from the first
// byte. It answers some addresses the way real services do, so every outcome can be tested:
//
//	MAIL FROM:<unverified@…>  553 5.7.1, the sender is not verified
//	RCPT TO:<reject…@…>       550 5.1.1, the address does not exist
//	RCPT TO:<later…@…>        451 4.3.0, try again later (only while the Busy file exists, when set)
//
// Each accepted message is written to Dir as <n>.eml, its envelope in the first two lines.
package smtptest

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

type Server struct {
	Name, User, Pass, Dir string
	TLS                   *tls.Config
	// Methods are the sign-in methods offered; PLAIN and LOGIN when empty.
	Methods string
	// Busy, when set, is a file whose removal makes the later… addresses take email again.
	Busy string

	seq atomic.Int64
}

// Serve answers connections on l until it is closed. With wrapped, l is a TLS listener.
func (s *Server) Serve(l net.Listener, wrapped bool) error {
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go s.session(c, wrapped)
	}
}

type session struct {
	*Server
	conn   net.Conn
	r      *bufio.Reader
	secure bool
	authed bool
	inMail bool
	from   string
	rcpts  []string
}

func (s *Server) session(c net.Conn, secure bool) {
	defer c.Close()
	ss := &session{Server: s, conn: c, r: bufio.NewReader(c), secure: secure}
	ss.reply("220 %s ESMTP test", s.Name)
	for {
		line, err := ss.r.ReadString('\n')
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		if !ss.handle(strings.ToUpper(verb), arg) {
			return
		}
	}
}

func (ss *session) reply(format string, a ...any) {
	fmt.Fprintf(ss.conn, format+"\r\n", a...)
}

// handle answers one command; false ends the session.
func (ss *session) handle(verb, arg string) bool {
	switch verb {
	case "EHLO", "HELO":
		ss.hello()
	case "STARTTLS":
		return ss.startTLS()
	case "AUTH":
		ss.auth(arg)
	case "MAIL":
		ss.mail(arg)
	case "RCPT":
		ss.rcpt(arg)
	case "DATA":
		return ss.data()
	case "RSET":
		ss.from, ss.rcpts, ss.inMail = "", nil, false
		ss.reply("250 2.0.0 ok")
	case "NOOP":
		ss.reply("250 2.0.0 ok")
	case "QUIT":
		ss.reply("221 2.0.0 bye")
		return false
	default:
		ss.reply("502 5.5.2 unknown command")
	}
	return true
}

func (ss *session) hello() {
	ss.reply("250-%s", ss.Name)
	if !ss.secure {
		ss.reply("250-STARTTLS")
	} else {
		methods := ss.Methods
		if methods == "" {
			methods = "PLAIN LOGIN"
		}
		ss.reply("250-AUTH %s", methods)
	}
	ss.reply("250-SIZE 52428800")
	ss.reply("250 8BITMIME")
}

func (ss *session) startTLS() bool {
	if ss.secure {
		ss.reply("503 5.5.1 TLS already active")
		return true
	}
	ss.reply("220 2.0.0 ready")
	tc := tls.Server(ss.conn, ss.TLS)
	if tc.Handshake() != nil {
		return false
	}
	ss.conn, ss.r, ss.secure = tc, bufio.NewReader(tc), true
	return true
}

func (ss *session) auth(arg string) {
	if !ss.secure {
		ss.reply("538 5.7.11 encryption required")
		return
	}
	mech, initial, _ := strings.Cut(arg, " ")
	var user, pass string
	switch strings.ToUpper(mech) {
	case "PLAIN":
		if initial == "" {
			initial = ss.prompt("")
		}
		b, _ := base64.StdEncoding.DecodeString(initial)
		if parts := strings.Split(string(b), "\x00"); len(parts) == 3 {
			user, pass = parts[1], parts[2]
		}
	case "LOGIN":
		u, _ := base64.StdEncoding.DecodeString(ss.prompt("VXNlcm5hbWU6"))
		p, _ := base64.StdEncoding.DecodeString(ss.prompt("UGFzc3dvcmQ6"))
		user, pass = string(u), string(p)
	default:
		ss.reply("504 5.5.4 unknown mechanism")
		return
	}
	if user != ss.User || pass != ss.Pass {
		ss.reply("535 5.7.8 Authentication credentials invalid")
		return
	}
	ss.authed = true
	ss.reply("235 2.7.0 Authentication successful")
}

func (ss *session) prompt(challenge string) string {
	ss.reply("334 %s", challenge)
	line, _ := ss.r.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

func address(arg string) string {
	_, a, _ := strings.Cut(arg, ":")
	a, _, _ = strings.Cut(strings.TrimSpace(a), " ")
	return strings.ToLower(strings.Trim(a, "<>"))
}

func (ss *session) mail(arg string) {
	if !ss.authed {
		ss.reply("530 5.7.0 Authentication required")
		return
	}
	from := address(arg)
	if strings.HasPrefix(from, "unverified@") {
		ss.reply("553 5.7.1 Sender address rejected: not verified")
		return
	}
	ss.from, ss.rcpts, ss.inMail = from, nil, true
	ss.reply("250 2.1.0 ok")
}

func (ss *session) busy() bool {
	if ss.Busy == "" {
		return true
	}
	_, err := os.Stat(ss.Busy)
	return err == nil
}

func (ss *session) rcpt(arg string) {
	to := address(arg)
	switch {
	case !ss.inMail:
		ss.reply("503 5.5.1 MAIL first")
	case strings.HasPrefix(to, "reject"):
		ss.reply("550 5.1.1 <%s>: Recipient address rejected: User unknown", to)
	case strings.HasPrefix(to, "later") && ss.busy():
		ss.reply("451 4.3.0 <%s>: Temporary failure, try again later", to)
	default:
		ss.rcpts = append(ss.rcpts, to)
		ss.reply("250 2.1.5 ok")
	}
}

func (ss *session) data() bool {
	if len(ss.rcpts) == 0 {
		ss.reply("554 5.5.1 no valid recipients")
		return true
	}
	ss.reply("354 end with <CRLF>.<CRLF>")
	var body strings.Builder
	fmt.Fprintf(&body, "X-Envelope-From: %s\r\nX-Envelope-To: %s\r\n", ss.from, strings.Join(ss.rcpts, ", "))
	for {
		line, err := ss.r.ReadString('\n')
		if err != nil {
			return false
		}
		if line == ".\r\n" || line == ".\n" {
			break
		}
		body.WriteString(strings.TrimPrefix(line, "."))
	}
	n := ss.seq.Add(1)
	if err := os.WriteFile(filepath.Join(ss.Dir, fmt.Sprintf("%d.eml", n)), []byte(body.String()), 0o644); err != nil {
		ss.reply("451 4.3.0 could not store the message")
		return true
	}
	ss.from, ss.rcpts, ss.inMail = "", nil, false
	ss.reply("250 2.0.0 ok: queued as %d", n)
	return true
}
