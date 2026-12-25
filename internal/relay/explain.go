package relay

import (
	"regexp"
	"strings"
)

// The first match wins, so the sender's address is named before any recipient's.
var explanations = []struct {
	re  *regexp.Regexp
	say string
}{
	{regexp.MustCompile(re(TurnedOff)), "Website email is turned off."},
	{regexp.MustCompile(`(?i)SASL authentication failed|authentication credentials invalid|\b535\b`), "The email service refused the username or password."},
	{regexp.MustCompile(`(?i)connection timed out|i/o timeout|network is unreachable|no route to host`), "The email service could not be reached. Some server providers block outgoing email ports."},
	{regexp.MustCompile(`(?i)connection refused`), "The email service refused the connection. Check its server name and port."},
	{regexp.MustCompile(`(?i)host or domain name not found|name service error|no such host`), "The email service's server name was not found."},
	{regexp.MustCompile(`(?i)certificate|TLS is required|TLS handshake|cannot start TLS|does not offer STARTTLS`), "The secure connection to the email service failed."},
	{regexp.MustCompile(`(?i)sender address rejected|sender .*(not verified|not allowed|not authori[sz]ed)|not owned by user`), "The email service refused the send-from address. It must be one your email service lets you send from."},
	{regexp.MustCompile(`(?i)user unknown|does not exist|no such user|recipient address rejected|\b5\.1\.1\b`), "This address does not exist."},
	{regexp.MustCompile(`(?i)size exceeds|message too large|\b5\.3\.4\b`), "The email is too large for the email service."},
	{regexp.MustCompile(`(?i)rate limit|too many|quota`), "The email service is limiting how much this server sends."},
	{regexp.MustCompile(`(?i)try again later|temporar`), "The receiving side asked to try again later."},
}

func re(s string) string { return regexp.QuoteMeta(s) }

// Explain says in plain words why Postfix could not send an email, from what it logged. An
// answer it does not know is shown as the email service gave it.
func Explain(said string) string {
	for _, e := range explanations {
		if e.re.MatchString(said) {
			return e.say
		}
	}
	said = strings.TrimPrefix(said, "delivery temporarily suspended: ")
	if _, answer, ok := strings.Cut(said, " said: "); ok {
		answer, _, _ = strings.Cut(answer, " (in reply to ")
		return "The email service answered: " + answer
	}
	return said
}
