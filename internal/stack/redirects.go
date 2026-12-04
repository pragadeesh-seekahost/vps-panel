package stack

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// Redirects are written into the site's Nginx config as exact-match
// locations, which Nginx picks before any other location of the site:
//
//	location = "/old" { return 301 "/new$is_args$args"; }
//
// Both values are double-quoted in the config. A source can hold no quote,
// backslash, dollar or control character, and a target only the characters
// a URL allows (no quote, backslash or dollar), so neither can end the
// quoted string or bring in an Nginx variable. Nginx matches the decoded
// path, so sources are stored decoded.

// MaxRedirects bounds how many redirects one site can have.
const MaxRedirects = 500

const (
	maxRedirectFrom = 1024
	maxRedirectTo   = 2048
)

// redirectToRe is what a target may contain: the characters URLs allow,
// except $ (written %24). Percent signs start an escape.
var redirectToRe = regexp.MustCompile(`^[A-Za-z0-9\-._~:/?#\[\]@!&'()*+,;=%]+$`)

var pctRe = regexp.MustCompile(`%(?:[0-9A-Fa-f]{2})?`)

// NormalizeRedirect cleans what a person typed: surrounding spaces go, the
// source is decoded (Nginx matches decoded paths) and characters outside
// ASCII in the target are percent-encoded. The result still has to pass
// ValidRedirect.
func NormalizeRedirect(r agentproto.Redirect) agentproto.Redirect {
	r.From = strings.TrimSpace(r.From)
	if dec, err := url.PathUnescape(r.From); err == nil {
		r.From = dec
	}
	to := strings.TrimSpace(r.To)
	var b strings.Builder
	for i := 0; i < len(to); i++ {
		c := to[i]
		if c >= 0x80 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	r.To = b.String()
	if r.Code == 0 {
		r.Code = 301
	}
	return r
}

// redirectKey is the path a source matches, without its trailing slash.
func redirectKey(from string) string {
	if from == "/" {
		return from
	}
	return strings.TrimSuffix(from, "/")
}

// RedirectPaths are the exact paths a source answers: with and without a
// trailing slash ("/" alone stays one).
func RedirectPaths(from string) []string {
	k := redirectKey(from)
	if k == "/" {
		return []string{"/"}
	}
	return []string{k, k + "/"}
}

// ValidRedirect checks one redirect of a site.
func ValidRedirect(r agentproto.Redirect, noIndex bool) error {
	if err := validRedirectFrom(r.From, noIndex); err != nil {
		return err
	}
	if err := validRedirectTo(r.From, r.To); err != nil {
		return err
	}
	if r.Code != 301 && r.Code != 302 {
		return fault.Invalid("a redirect is 301 (permanent) or 302 (temporary)")
	}
	return nil
}

func validRedirectFrom(f string, noIndex bool) error {
	switch {
	case f == "":
		return fault.Invalid("enter the path to redirect, such as /old-page")
	case !strings.HasPrefix(f, "/"):
		return fault.Invalid(fmt.Sprintf("%s: the path to redirect starts with /", f))
	case len(f) > maxRedirectFrom:
		return fault.Invalid("the path to redirect is too long")
	case !utf8.ValidString(f):
		return fault.Invalid("the path to redirect is not valid text")
	case strings.ContainsAny(f, "?#"):
		return fault.Invalid(fmt.Sprintf("%s: only the path can be redirected, not the part after ? or #", f))
	case strings.ContainsAny(f, `"\$`):
		return fault.Invalid(fmt.Sprintf("%s: the path to redirect cannot contain \", \\ or $", f))
	case strings.Contains(f, "//") || strings.Contains(f+"/", "/./") || strings.Contains(f+"/", "/../"):
		return fault.Invalid(fmt.Sprintf("%s: the path cannot contain //, /./ or /../", f))
	case strings.HasPrefix(f, "/.well-known/"):
		return fault.Invalid("/.well-known/ is needed for certificates and cannot be redirected")
	case noIndex && redirectKey(f) == "/robots.txt":
		return fault.Invalid("a staging copy serves its own robots.txt")
	}
	for _, c := range f {
		if unicode.IsControl(c) {
			return fault.Invalid("the path to redirect cannot contain control characters")
		}
	}
	return nil
}

func validRedirectTo(f, t string) error {
	switch {
	case t == "":
		return fault.Invalid(fmt.Sprintf("%s: enter where it goes: a path such as /new-page or a full address such as https://example.com/page", f))
	case len(t) > maxRedirectTo:
		return fault.Invalid("the address to redirect to is too long")
	case strings.Contains(t, "$"):
		return fault.Invalid(fmt.Sprintf("%s: write $ as %%24 in the address to redirect to", t))
	case !redirectToRe.MatchString(t):
		return fault.Invalid(fmt.Sprintf("%s: the address to redirect to has spaces or characters an address cannot hold (write a space as %%20)", t))
	}
	for _, m := range pctRe.FindAllString(t, -1) {
		if len(m) != 3 {
			return fault.Invalid(fmt.Sprintf("%s: %% must be followed by two hex digits", t))
		}
	}
	switch {
	case strings.HasPrefix(t, "/"):
		if strings.HasPrefix(t, "//") {
			return fault.Invalid(fmt.Sprintf("%s: start a full address with https://", t))
		}
		p := t
		if i := strings.IndexAny(p, "?#"); i >= 0 {
			p = p[:i]
		}
		if dec, err := url.PathUnescape(p); err == nil && redirectKey(dec) == redirectKey(f) {
			return fault.Invalid(fmt.Sprintf("%s would redirect to itself", f))
		}
	case strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://"):
		u, err := url.Parse(t)
		if err != nil || u.Host == "" || u.User != nil {
			return fault.Invalid(fmt.Sprintf("%s is not a valid address", t))
		}
	default:
		return fault.Invalid(fmt.Sprintf("%s: start with / for a page of this site, or https:// for another address", t))
	}
	return nil
}

// ValidRedirects checks a site's redirects: each one, their number, and
// that no two answer the same path.
func ValidRedirects(rs []agentproto.Redirect, noIndex bool) error {
	if len(rs) > MaxRedirects {
		return fault.Invalid(fmt.Sprintf("a site can have at most %d redirects", MaxRedirects))
	}
	seen := map[string]bool{}
	for _, r := range rs {
		if err := ValidRedirect(r, noIndex); err != nil {
			return err
		}
		k := redirectKey(r.From)
		if seen[k] {
			return fault.Invalid(fmt.Sprintf("%s is redirected twice", r.From))
		}
		seen[k] = true
	}
	return nil
}

// redirectRule is a redirect as the Nginx template writes it.
type redirectRule struct {
	Paths []string
	Code  int
	To    string // with the visitor's query string added when it has none
}

func redirectRules(rs []agentproto.Redirect) []redirectRule {
	out := make([]redirectRule, 0, len(rs))
	for _, r := range rs {
		to := r.To
		if !strings.ContainsAny(to, "?#") {
			to += "$is_args$args"
		}
		out = append(out, redirectRule{Paths: RedirectPaths(r.From), Code: r.Code, To: to})
	}
	return out
}
