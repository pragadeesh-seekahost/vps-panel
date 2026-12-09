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

const MaxRedirects = 500

const (
	maxRedirectFrom = 1024
	maxRedirectTo   = 2048
)

// No $: Nginx would expand it.
var redirectToRe = regexp.MustCompile(`^[A-Za-z0-9\-._~:/?#\[\]@!&'()*+,;=%]+$`)

var (
	pctRe    = regexp.MustCompile(`%(?:[0-9A-Fa-f]{2})?`)
	escapeRe = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
)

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

func redirectKey(from string) string {
	if from == "/" {
		return from
	}
	return strings.TrimSuffix(from, "/")
}

func RedirectPaths(from string) []string {
	k := redirectKey(from)
	if k == "/" {
		return []string{"/"}
	}
	return []string{k, k + "/"}
}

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
	case f != strings.TrimSpace(f):
		return fault.Invalid(fmt.Sprintf("%q: the path to redirect cannot end with a space", f))
	case strings.ContainsAny(f, "?#"):
		return fault.Invalid(fmt.Sprintf("%s: only the path can be redirected, not the part after ? or #", f))
	case strings.ContainsAny(f, `"\$`):
		return fault.Invalid(fmt.Sprintf("%s: the path to redirect cannot contain \", \\ or $", f))
	case escapeRe.MatchString(f):
		// The page sends every redirect back on each save, so a stored path must not decode again.
		return fault.Invalid(fmt.Sprintf("%s: write the path as the browser shows it, without %%25", f))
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

type redirectRule struct {
	Paths []string
	Code  int
	To    string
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
