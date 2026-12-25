package smtpclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/smtptest"
)

// start runs the test email service on the loopback and returns how to reach it.
func start(t *testing.T, wrapped bool, methods string) (Server, string) {
	t.Helper()
	cfg, ca, err := smtptest.Certificate("localhost")
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca)
	dir := t.TempDir()
	srv := &smtptest.Server{Name: "localhost", User: "me@example.com", Pass: "pa ss", Dir: dir, TLS: cfg, Methods: methods}
	var l net.Listener
	if wrapped {
		l, err = tls.Listen("tcp", "127.0.0.1:0", cfg)
	} else {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go srv.Serve(l, wrapped)
	security := SecurityStartTLS
	if wrapped {
		security = SecurityTLS
	}
	return Server{Host: "localhost", Port: l.Addr().(*net.TCPAddr).Port, Security: security, Username: "me@example.com", Password: "pa ss", RootCAs: pool}, dir
}

func send(t *testing.T, s Server) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cl, err := Dial(ctx, s)
	if err != nil {
		return err
	}
	defer cl.Close()
	if err := cl.Mail("me@example.com"); err != nil {
		return err
	}
	if err := cl.Rcpt("you@example.com"); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte("Subject: hi\r\n\r\nhello\r\n")); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

func TestSignInWays(t *testing.T) {
	for _, c := range []struct {
		name    string
		wrapped bool
		methods string
	}{{"STARTTLS with PLAIN", false, ""}, {"TLS with PLAIN", true, "PLAIN"}, {"STARTTLS with only LOGIN", false, "LOGIN"}, {"TLS with only LOGIN", true, "LOGIN XOAUTH2"}} {
		t.Run(c.name, func(t *testing.T) {
			s, dir := start(t, c.wrapped, c.methods)
			if err := send(t, s); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(dir, "1.eml"))
			if err != nil || !strings.Contains(string(b), "hello") {
				t.Fatalf("message not delivered: %v %q", err, b)
			}
		})
	}
}

func TestSignInRefused(t *testing.T) {
	s, _ := start(t, false, "")
	s.Password = "wrong"
	if err := send(t, s); err == nil || !strings.Contains(err.Error(), "535") {
		t.Fatalf("err = %v", err)
	}
	s, _ = start(t, true, "CRAM-MD5")
	if err := send(t, s); err == nil || !strings.Contains(err.Error(), "no sign-in method") {
		t.Fatalf("err = %v", err)
	}
}

// The certificate must be valid for the name dialled: a server that only pretends to be the
// email service never sees the password.
func TestCertificateChecked(t *testing.T) {
	s, _ := start(t, false, "")
	s.RootCAs = x509.NewCertPool()
	if err := send(t, s); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("err = %v", err)
	}
	s, _ = start(t, true, "")
	s.Host = "127.0.0.1"
	if err := send(t, s); err == nil {
		t.Fatal("certificate for another name accepted")
	}
}

func TestLoginAuthNeedsTLS(t *testing.T) {
	if _, _, err := (loginAuth{"u", "p"}).Start(&smtp.ServerInfo{Name: "localhost", Auth: []string{"LOGIN"}}); err == nil {
		t.Fatal("LOGIN without TLS")
	}
	if _, err := (loginAuth{"u", "p"}).Next([]byte("Domain:"), true); err == nil {
		t.Fatal("answered an unknown question")
	}
}
