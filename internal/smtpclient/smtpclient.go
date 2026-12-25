// Package smtpclient connects to an email service and signs in, for alert emails and for checking
// website email's settings before they are used.
package smtpclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
)

type Server struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	// RootCAs replaces the system's trusted certificates, for tests.
	RootCAs *x509.CertPool
}

// Dial connects to s, secures the connection as s.Security says and signs in when s has a
// username. The client's deadline is ctx's.
func Dial(ctx context.Context, s Server) (*smtp.Client, error) {
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	cfg := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.RootCAs}
	var conn net.Conn
	var err error
	if s.Security == SecurityTLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: cfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := secure(cl, s, cfg); err != nil {
		cl.Close()
		return nil, err
	}
	return cl, nil
}

func secure(cl *smtp.Client, s Server, cfg *tls.Config) error {
	if s.Security == SecurityStartTLS {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("the server does not offer STARTTLS")
		}
		if err := cl.StartTLS(cfg); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if s.Username == "" {
		return nil
	}
	auth, err := chooseAuth(cl, s)
	if err != nil {
		return err
	}
	if err := cl.Auth(auth); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	return nil
}

// PLAIN is preferred; LOGIN is the only method some services offer. Both send the password
// as it is, so net/smtp's PlainAuth and loginAuth refuse to do it without TLS.
func chooseAuth(cl *smtp.Client, s Server) (smtp.Auth, error) {
	ok, methods := cl.Extension("AUTH")
	if !ok {
		return nil, errors.New("the server does not offer to sign in")
	}
	offered := strings.Fields(strings.ToUpper(methods))
	switch {
	case slices.Contains(offered, "PLAIN"):
		return smtp.PlainAuth("", s.Username, s.Password, s.Host), nil
	case slices.Contains(offered, "LOGIN"):
		return loginAuth{s.Username, s.Password}, nil
	}
	return nil, fmt.Errorf("the server offers no sign-in method the panel supports (it offers %s)", methods)
}

type loginAuth struct{ user, pass string }

func (a loginAuth) Start(si *smtp.ServerInfo) (string, []byte, error) {
	if !si.TLS {
		return "", nil, errors.New("unencrypted connection")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.pass), nil
	}
	return nil, fmt.Errorf("unexpected sign-in question %q", challenge)
}
