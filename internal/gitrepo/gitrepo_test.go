package gitrepo

import (
	"strings"
	"testing"
)

func TestValidURL(t *testing.T) {
	good := []string{
		"https://github.com/priya/shop.git",
		"https://github.com/priya/shop",
		"https://gitlab.example.com:8443/team/sub/shop.git",
		"git@github.com:priya/shop.git",
		"git@bitbucket.org:team/shop",
		"ssh://git@git.example.com:2222/priya/shop.git",
		"ssh://deploy_user@git.example.com/srv/shop.git",
	}
	for _, u := range good {
		if err := ValidURL(u); err != nil {
			t.Errorf("ValidURL(%q) = %v", u, err)
		}
	}
	bad := map[string]string{
		"":                                               "Enter",
		"https://priya:token@github.com/a/b":             "Leave the username",
		"https://ghp_x@github.com/a/b":                   "Leave the username",
		"http://github.com/a/b":                          "Enter the address",
		"file:///home/x/repo":                            "Enter the address",
		"/home/x/repo":                                   "Enter the address",
		"git://github.com/a/b":                           "Enter the address",
		"ext::sh -c touch% /tmp/x":                       "Enter the address",
		"-uhelp@github.com:a/b":                          "Enter the address",
		"git@-oProxyCommand=x:a/b":                       "Enter the address",
		"git@github.com:-a/b":                            "Enter the address",
		"git@github.com:../etc":                          "not valid",
		"https://github.com/a/b c":                       "Enter the address",
		"https://github.com/a/b\n":                       "Enter the address",
		"https://192.168.1.10/a/b":                       "Enter the address",
		"git@localhost:a/b":                              "Enter the address",
		"https://github.com/" + strings.Repeat("a", 300): "not valid",
	}
	for u, want := range bad {
		err := ValidURL(u)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ValidURL(%q) = %v, want it to say %q", u, err, want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"  https://GitHub.com/Priya/Shop.git ": "https://github.com/Priya/Shop.git",
		"git@GitHub.COM:Priya/Shop.git":        "git@github.com:Priya/Shop.git",
		"ssh://Git@Git.Example.com:22/Shop":    "ssh://Git@git.example.com:22/Shop",
		"shop":                                 "shop",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSSH(t *testing.T) {
	if SSH("https://github.com/a/b") || !SSH("git@github.com:a/b") || !SSH("ssh://git@h.example/a") {
		t.Fatal("SSH tells the transports apart wrongly")
	}
}

func TestValidBranch(t *testing.T) {
	for _, b := range []string{"main", "release/2.1", "feature_x-y", "v1.2.3"} {
		if err := ValidBranch(b); err != nil {
			t.Errorf("ValidBranch(%q) = %v", b, err)
		}
	}
	for _, b := range []string{"", "-main", "a..b", "a//b", "a/.b", "a/", "a.", "a.lock", "a b", "a~1", "a^", "a:b", "@{1}", strings.Repeat("a", 201)} {
		if ValidBranch(b) == nil {
			t.Errorf("ValidBranch(%q) accepted it", b)
		}
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/priya/shop.git":             "priya/shop",
		"git@github.com:priya/shop.git":                 "priya/shop",
		"git@gitlab.com:team/sub/shop":                  "team/sub/shop",
		"https://git.example.com:8443/team/shop.git":    "git.example.com/team/shop",
		"ssh://git@git.example.com:2222/priya/shop.git": "git.example.com/priya/shop",
		"https://bitbucket.org/team/shop/":              "team/shop",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExplain(t *testing.T) {
	for out, want := range map[string]string{
		"git@github.com: Permission denied (publickey).\r\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.": "refused the deploy key",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":                                                                                                 "private",
		"remote: Repository not found.\nfatal: repository 'https://github.com/priya/nope.git/' not found":                                                                                    "was not found",
		"ERROR: Repository not found.\nfatal: Could not read from remote repository.":                                                                                                        "was not found",
		"@@@@@@@@@@@\n@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nHost key verification failed.\nfatal: Could not read":                                                     "identity has changed",
		"ssh: Could not resolve hostname git.nope.example: Name or service not known\nfatal: Could not read from remote repository.":                                                         "name was not found",
		"fatal: unable to access 'https://git.nope.example/a/b.git/': Could not resolve host: git.nope.example":                                                                              "name was not found",
		"ssh: connect to host git.example.com port 22: Connection timed out":                                                                                                                 "could not be reached",
		"ssh: connect to host git.example.com port 2222: Connection refused":                                                                                                                 "refused the connection",
		"fatal: unable to access 'https://git.example.com/a.git/': SSL certificate problem: self-signed certificate":                                                                         "not trusted",
		"fatal: couldn't find remote ref refs/heads/nope":                                                                                                                                    "no branch",
		"error: unable to write file app.js: No space left on device":                                                                                                                        "disk is full",
		"warning: x\nfatal: bad object HEAD":                                                                                                                                                 "Git said: bad object HEAD",
		"":                                                                                                                                                                                   "without saying why",
	} {
		if got := Explain(out); !strings.Contains(got, want) {
			t.Errorf("Explain(%q) = %q, want it to say %q", out, got, want)
		}
	}
}
