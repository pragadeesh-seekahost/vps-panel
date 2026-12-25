package gitrepo

import (
	"regexp"
	"strings"
)

const (
	// NoBranch is the reason when the repository answers but has no such branch.
	NoBranch    = "The repository has no branch with this name."
	saidPrivate = "This repository is private. Use its SSH address (git@…) and add the deploy key to the repository."
)

// The first match wins: a refused key is named before the "could not read from remote" Git adds.
var explanations = []struct {
	re  *regexp.Regexp
	say string
}{
	{regexp.MustCompile(`(?i)permission denied \(publickey`), "The Git host refused the deploy key. Add the key to the repository's deploy keys; read access is enough."},
	{regexp.MustCompile(`(?i)could not read (username|password)|authentication failed|terminal prompts disabled`), saidPrivate},
	{regexp.MustCompile(`(?i)repository .*not found|not found.*repository|does not appear to be a git repository|project you were looking for could not be found`), "The repository was not found. Check its address. A private repository needs its SSH address (git@…) and the deploy key."},
	{regexp.MustCompile(`(?i)host key verification failed|remote host identification has changed`), "The Git host's identity has changed since this website first connected to it. If the host really changed its key, disconnect the repository and connect it again."},
	{regexp.MustCompile(`(?i)could not resolve host`), "The Git host's name was not found. Check the repository's address."},
	{regexp.MustCompile(`(?i)connection timed out|operation timed out|network is unreachable|no route to host`), "The Git host could not be reached from this server."},
	{regexp.MustCompile(`(?i)connection refused`), "The Git host refused the connection. Check the repository's address."},
	{regexp.MustCompile(`(?i)ssl certificate problem|certificate verification failed|unable to get local issuer`), "The secure connection to the Git host failed: its certificate is not trusted."},
	{regexp.MustCompile(`(?i)couldn't find remote ref`), NoBranch},
	{regexp.MustCompile(`(?i)no space left on device`), "The server's disk is full."},
}

// Explain says in plain words why Git failed, from what it printed. An error it does not know
// is shown as Git gave it.
func Explain(output string) string {
	for _, e := range explanations {
		if e.re.MatchString(output) {
			return e.say
		}
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "fatal: ") || strings.HasPrefix(l, "error: ") {
			return "Git said: " + l[strings.Index(l, " ")+1:]
		}
	}
	return "Git failed without saying why."
}
