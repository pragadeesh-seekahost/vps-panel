// Package stack holds the pure parts of managing the web stack: validating
// site names, choosing paths and rendering the Nginx and PHP-FPM
// configuration the agent writes. Nothing here touches the system, so it can
// be tested exhaustively; the agent applies the results.
package stack

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// PHPVersions are the PHP releases the panel can install and assign to
// sites, oldest first.
var PHPVersions = []string{"8.1", "8.2", "8.3", "8.4"}

// NativePHP is the PHP version each supported Ubuntu release ships itself;
// the others come from the ondrej/php PPA.
var NativePHP = map[string]string{"jammy": "8.1", "noble": "8.3"}

const (
	// SitesDir holds one vhost per site, included from the panel's http-level config.
	SitesDir = "/etc/nginx/skpanel/sites"
	// PanelConf is the panel's http-level Nginx config.
	PanelConf = "/etc/nginx/conf.d/skpanel.conf"
	// ACMESnippet serves HTTP-01 challenges; every vhost includes it.
	ACMESnippet = "/etc/nginx/skpanel/acme.conf"
	// DefaultSite answers requests for unknown host names.
	DefaultSite = "/etc/nginx/skpanel/default.conf"
	// ACMERoot is the challenge webroot (root-owned, world-readable).
	ACMERoot = "/var/www/skpanel-acme"
	// CertDir holds each site's certificate as <slug>/fullchain.pem and privkey.pem.
	CertDir = "/etc/ssl/skpanel"
	// NginxLogDir keeps site access logs out of the site user's reach, so a
	// symlink in the site's home can never redirect a root-opened log file.
	NginxLogDir = "/var/log/nginx"
)

var (
	slugRe  = regexp.MustCompile(`^[a-z][a-z0-9]{0,23}$`)
	labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// Invalid is a validation message safe to show to the user.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// ValidSlug reports whether s can name a site's system user and files.
func ValidSlug(s string) error {
	if !slugRe.MatchString(s) {
		return Invalid("site id must be 1-24 lowercase letters and digits, starting with a letter")
	}
	return nil
}

// ValidPHP reports whether v is a PHP version the panel manages.
func ValidPHP(v string) error {
	if !slices.Contains(PHPVersions, v) {
		return Invalid(fmt.Sprintf("PHP %s is not supported; choose one of %s", v, strings.Join(PHPVersions, ", ")))
	}
	return nil
}

// ValidDomain checks an ASCII (already IDNA-encoded) host name. It must be
// lowercase, have at least two labels and must not be an IP address.
func ValidDomain(d string) error {
	if d == "" {
		return Invalid("enter a domain name")
	}
	if len(d) > 253 {
		return Invalid("domain name is too long")
	}
	if d != strings.ToLower(d) {
		return Invalid("domain name must be lowercase")
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return Invalid(fmt.Sprintf("%q is not a full domain name (for example example.com)", d))
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return Invalid(fmt.Sprintf("%q is not a valid domain name", d))
		}
	}
	tld := labels[len(labels)-1]
	if strings.Trim(tld, "0123456789") == "" {
		return Invalid("an IP address cannot be used as a site domain")
	}
	return nil
}

// SlugFor proposes a slug for a domain: its letters and digits, starting
// with a letter, at most 20 characters so a numeric suffix can be added to
// keep it unique.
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

// Site paths and names, all derived from the slug so the agent never takes
// a path from its caller.

func SystemUser(slug string) string { return "s_" + slug }
func HomeDir(slug string) string    { return "/home/" + SystemUser(slug) }
func DocRoot(slug string) string    { return HomeDir(slug) + "/public" }
func PoolName(slug string) string   { return "skp-" + slug }
func PoolFile(php, slug string) string {
	return "/etc/php/" + php + "/fpm/pool.d/" + PoolName(slug) + ".conf"
}
func PoolSocket(slug string) string { return "/run/php/" + PoolName(slug) + ".sock" }
func VhostFile(slug string) string  { return SitesDir + "/" + slug + ".conf" }
func FPMUnit(php string) string     { return "php" + php + "-fpm" }
func FPMBinary(php string) string   { return "/usr/sbin/php-fpm" + php }
func CertFile(slug string) string   { return CertDir + "/" + slug + "/fullchain.pem" }
func KeyFile(slug string) string    { return CertDir + "/" + slug + "/privkey.pem" }
