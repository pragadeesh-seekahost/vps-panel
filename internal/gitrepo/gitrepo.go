// Package gitrepo checks the Git repository addresses and branch names a website deploys from,
// and says in plain words why Git could not reach one.
package gitrepo

import (
	"regexp"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

const maxURL = 300

var (
	host = `([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}`
	path = `[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*/?`
	// Only https and SSH: no credentials in the address (private repositories use the deploy key),
	// and nothing Git would read as a local path or an option.
	httpsRe = regexp.MustCompile(`^https://` + host + `(:[0-9]{1,5})?/` + path + `$`)
	sshRe   = regexp.MustCompile(`^ssh://[a-z0-9_][a-z0-9_.-]{0,31}@` + host + `(:[0-9]{1,5})?/` + path + `$`)
	scpRe   = regexp.MustCompile(`^[a-z0-9_][a-z0-9_.-]{0,31}@` + host + `:` + path + `$`)

	branchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
)

// Normalize trims the address and lowercases its host, as Git hosts treat it.
func Normalize(url string) string {
	url = strings.TrimSpace(url)
	switch {
	case strings.HasPrefix(url, "https://"), strings.HasPrefix(url, "ssh://"):
		scheme, rest, _ := strings.Cut(url, "://")
		auth, rest, _ := strings.Cut(rest, "/")
		return scheme + "://" + lowerHost(auth) + "/" + rest
	default:
		auth, rest, ok := strings.Cut(url, ":")
		if !ok {
			return url
		}
		return lowerHost(auth) + ":" + rest
	}
}

func lowerHost(auth string) string {
	if user, h, ok := strings.Cut(auth, "@"); ok {
		return user + "@" + strings.ToLower(h)
	}
	return strings.ToLower(auth)
}

// ValidURL accepts an https address (https://github.com/owner/shop.git) or an SSH one
// (git@github.com:owner/shop.git or ssh://git@host/owner/shop.git).
func ValidURL(url string) error {
	if url == "" {
		return fault.Invalid("Enter the repository's address.")
	}
	if len(url) > maxURL || strings.Contains(url, "..") {
		return fault.Invalid("This repository address is not valid.")
	}
	if strings.HasPrefix(url, "https://") && strings.Contains(strings.SplitN(url[8:], "/", 2)[0], "@") {
		return fault.Invalid("Leave the username and password out of the address. For a private repository, use its SSH address (git@…) with the deploy key.")
	}
	if httpsRe.MatchString(url) || sshRe.MatchString(url) || scpRe.MatchString(url) {
		return nil
	}
	return fault.Invalid("Enter the address Git clones from, such as https://github.com/owner/repository.git or git@github.com:owner/repository.git.")
}

// SSH says whether Git reaches the repository over SSH, which is when the deploy key is used.
func SSH(url string) bool { return !strings.HasPrefix(url, "https://") }

// ValidBranch accepts the branch names Git allows, except the rare ones a mistake is likelier than.
func ValidBranch(b string) error {
	if b == "" {
		return fault.Invalid("Enter the branch to deploy.")
	}
	if !branchRe.MatchString(b) || strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "/.") ||
		strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") {
		return fault.Invalid("This branch name is not valid.")
	}
	return nil
}

// Name is the short name of a repository: "owner/shop" on the big Git hosts, with the host
// in front on any other.
func Name(url string) string {
	var h, p string
	switch {
	case strings.HasPrefix(url, "https://"), strings.HasPrefix(url, "ssh://"):
		_, rest, _ := strings.Cut(url, "://")
		h, p, _ = strings.Cut(rest, "/")
		if _, after, ok := strings.Cut(h, "@"); ok {
			h = after
		}
		h, _, _ = strings.Cut(h, ":")
	default:
		auth, rest, _ := strings.Cut(url, ":")
		_, h, _ = strings.Cut(auth, "@")
		p = rest
	}
	p = strings.TrimSuffix(strings.TrimSuffix(p, "/"), ".git")
	switch h {
	case "github.com", "gitlab.com", "bitbucket.org":
		return p
	}
	return h + "/" + p
}
