// Package relay is website email: every email this server's websites send goes out through the
// owner's email service (Gmail, Brevo, Amazon SES …). It holds the settings and their checks,
// renders the Postfix configuration that does the sending, and reads Postfix's log into what
// happened to each email. It does no I/O; the agent applies it.
package relay

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// Settings are the email service to send through and the address emails without a sender of
// their own go out from.
type Settings = agentproto.MailRelay

const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
)

var (
	hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// The local part is kept to characters that mean nothing in a Postfix regexp table.
	plainAddr = regexp.MustCompile(`^[a-zA-Z0-9._+-]{1,64}@([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
)

// Normalize lowercases the names that are case-insensitive and trims what people paste around
// them. The password is kept exactly as typed.
func Normalize(s Settings) Settings {
	s.Host = strings.ToLower(strings.TrimSpace(s.Host))
	s.Username = strings.TrimSpace(s.Username)
	s.From = strings.TrimSpace(s.From)
	if at := strings.LastIndexByte(s.From, '@'); at > 0 {
		s.From = s.From[:at] + strings.ToLower(s.From[at:])
	}
	return s
}

func Validate(s Settings) error {
	if err := validHost(s.Host); err != nil {
		return err
	}
	if s.Port < 1 || s.Port > 65535 {
		return fault.Invalid("enter the email service's port (usually 587, or 465 for TLS)")
	}
	if s.Security != SecurityStartTLS && s.Security != SecurityTLS {
		return fault.Invalid("choose STARTTLS or TLS")
	}
	// Postfix reads the login as "username:password" on one line.
	if s.Username == "" || len(s.Username) > 256 || strings.ContainsAny(s.Username, ":") || hasSpaceOrControl(s.Username) {
		return fault.Invalid("enter the username of your email service account, without spaces")
	}
	if s.Password == "" || len(s.Password) > 256 || hasControl(s.Password) || strings.TrimSpace(s.Password) != s.Password {
		return fault.Invalid("enter the password of your email service account")
	}
	if ValidAddress(s.From) != nil {
		return fault.Invalid("enter the send-from address, for example noreply@example.com")
	}
	return nil
}

// ValidAddress accepts a plain email address (no display name), such as where a test email goes.
func ValidAddress(a string) error {
	if len(a) > 254 || !plainAddr.MatchString(a) {
		return fault.Invalid("enter an email address, for example you@example.com")
	}
	return nil
}

func validHost(h string) error {
	labels := strings.Split(h, ".")
	if len(h) > 253 || len(labels) < 2 {
		return fault.Invalid("enter the email service's server name, for example smtp-relay.brevo.com")
	}
	for _, l := range labels {
		if !hostLabel.MatchString(l) {
			return fault.Invalid(fmt.Sprintf("%q is not a valid server name", h))
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return fault.Invalid("enter the email service's server name, not an IP address")
	}
	return nil
}

func hasControl(s string) bool { return strings.IndexFunc(s, unicode.IsControl) >= 0 }

func hasSpaceOrControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
}
