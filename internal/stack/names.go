// Package stack validates site settings and renders the web stack's configuration.
package stack

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

var PHPVersions = []string{"8.1", "8.2", "8.3", "8.4", "8.5"}

const (
	SitesDir    = "/etc/nginx/skpanel/sites"
	PanelConf   = "/etc/nginx/conf.d/skpanel.conf"
	ACMESnippet = "/etc/nginx/skpanel/acme.conf"
	DefaultSite = "/etc/nginx/skpanel/default.conf"
	ACMERoot    = "/var/www/skpanel-acme"
	CertDir     = "/etc/ssl/skpanel"
	// The certificate of the HTTPS server for host names no site serves. No slug has a hyphen.
	DefaultCertFile = CertDir + "/default-server/cert.pem"
	DefaultKeyFile  = CertDir + "/default-server/key.pem"
	// Outside the site user's reach, so a symlink in the site's home cannot redirect a root-opened log.
	NginxLogDir = "/var/log/nginx"
)

// The agent's own short-lived database logins; a site's logins (its id, _, a name) must never look like them.
const (
	ImportLoginPrefix = "skpimp_"
	PMALoginPrefix    = "skppma_"
)

func ReservedSlug(s string) bool { return s+"_" == ImportLoginPrefix || s+"_" == PMALoginPrefix }

var (
	slugRe  = regexp.MustCompile(`^[a-z][a-z0-9]{0,23}$`)
	labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

func ValidSlug(s string) error {
	if !slugRe.MatchString(s) {
		return fault.Invalid("site id must be 1-24 lowercase letters and digits, starting with a letter")
	}
	return nil
}

func ValidPHP(v string) error {
	if !slices.Contains(PHPVersions, v) {
		return fault.Invalid(fmt.Sprintf("PHP %s is not supported; choose one of %s", v, strings.Join(PHPVersions, ", ")))
	}
	return nil
}

func ValidDomain(d string) error {
	if d == "" {
		return fault.Invalid("enter a domain name")
	}
	if len(d) > 253 {
		return fault.Invalid("domain name is too long")
	}
	if d != strings.ToLower(d) {
		return fault.Invalid("domain name must be lowercase")
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return fault.Invalid(fmt.Sprintf("%q is not a full domain name (for example example.com)", d))
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return fault.Invalid(fmt.Sprintf("%q is not a valid domain name", d))
		}
	}
	tld := labels[len(labels)-1]
	if strings.Trim(tld, "0123456789") == "" {
		return fault.Invalid("an IP address cannot be used as a site domain")
	}
	return nil
}

func SlugFor(domain string) string {
	var b strings.Builder
	for _, r := range strings.TrimPrefix(domain, "www.") {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if b.Len() == 0 && r >= '0' && r <= '9' {
				b.WriteByte('s')
			}
			b.WriteRune(r)
		}
		if b.Len() >= 20 {
			break
		}
	}
	if b.Len() == 0 {
		return "site"
	}
	return b.String()
}

func SystemUser(slug string) string { return "s_" + slug }
func HomeDir(slug string) string    { return "/home/" + SystemUser(slug) }
func DocRoot(slug string) string    { return HomeDir(slug) + "/public" }
func PoolName(slug string) string   { return "skp-" + slug }
func VhostFile(slug string) string  { return SitesDir + "/" + slug + ".conf" }
func CertFile(slug string) string   { return CertDir + "/" + slug + "/fullchain.pem" }
func KeyFile(slug string) string    { return CertDir + "/" + slug + "/privkey.pem" }
