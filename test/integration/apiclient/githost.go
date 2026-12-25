package main

import (
	"crypto/tls"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/smtptest"
)

// gitHTTPSAddr is where gitHTTPS serves the Git host's repositories, read-only, the way a public
// repository is served over https.
const gitHTTPSAddr = "127.0.0.1:8444"

// gitRepo is a repository on the Git host, with a work tree its commits are made in.
type gitRepo struct{ name string }

func (r gitRepo) bare() string  { return gitHome + "/" + r.name + ".git" }
func (r gitRepo) work() string  { return gitHome + "/" + r.name + "-work" }
func (r gitRepo) ssh() string   { return gitUser + "@" + gitName + ":" + r.name + ".git" }
func (r gitRepo) https() string { return "https://" + gitName + ":8444/" + r.name + ".git" }

func gitHost() {
	if _, err := os.Stat(gitHome); err != nil {
		run("useradd", "--create-home", "--shell", "/usr/bin/git-shell", gitUser)
	}
}

func (r gitRepo) create() {
	run("runuser", "-u", gitUser, "--", "git", "init", "--quiet", "--bare", "--initial-branch=main", r.bare())
	run("runuser", "-u", gitUser, "--", "git", "init", "--quiet", "--initial-branch=main", r.work())
	r.git("remote", "add", "origin", r.bare())
}

func (r gitRepo) git(args ...string) string {
	out, err := exec.Command("runuser", append([]string{"-u", gitUser, "--", "git", "-C", r.work(), "-c", "user.name=CI", "-c", "user.email=ci@ci-test.example"}, args...)...).CombinedOutput()
	expect(err == nil, "git %v: %v\n%s", args, err, out)
	return strings.TrimSpace(string(out))
}

// commit writes files into the work tree, commits everything there, pushes the branch and
// returns the commit.
func (r gitRepo) commit(subject string, files map[string]string) string {
	for name, body := range files {
		expect(os.WriteFile(r.work()+"/"+name, []byte(body), 0o644) == nil, "write %s", name)
	}
	run("chown", "-R", gitUser+":"+gitUser, r.work())
	r.git("add", "--all")
	r.git("commit", "--quiet", "-m", subject)
	r.git("push", "--quiet", "origin", "HEAD")
	r.serve()
	return r.git("rev-parse", "HEAD")
}

// serve updates the files Git reads a repository by over plain https.
func (r gitRepo) serve() {
	run("runuser", "-u", gitUser, "--", "git", "-C", r.bare(), "update-server-info")
}

// authorize lets exactly these deploy keys read the Git host's repositories over SSH.
func authorize(keys ...string) {
	run("install", "-d", "-m", "700", "-o", gitUser, "-g", gitUser, gitHome+"/.ssh")
	var lines strings.Builder
	for _, k := range keys {
		lines.WriteString("restrict " + k + "\n")
	}
	expect(os.WriteFile(gitHome+"/.ssh/authorized_keys", []byte(lines.String()), 0o600) == nil, "write authorized_keys")
	run("chown", gitUser+":"+gitUser, gitHome+"/.ssh/authorized_keys")
}

// gitHTTPS serves the Git host's bare repositories over https with a certificate from a CA of
// its own. trust makes this server trust that CA, as it trusts a real Git host's. The returned
// function stops serving and removes the CA.
func gitHTTPS() (trust, stop func()) {
	cfg, ca, err := smtptest.Certificate(gitName)
	expect(err == nil, "Git host certificate: %v", err)
	l, err := tls.Listen("tcp", gitHTTPSAddr, cfg)
	expect(err == nil, "listen on %s: %v", gitHTTPSAddr, err)
	files := http.FileServer(http.Dir(gitHome))
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if first, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/"); !strings.HasSuffix(first, ".git") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(l) }()
	caFile := "/usr/local/share/ca-certificates/skpanel-test-git.crt"
	trust = func() {
		expect(os.WriteFile(caFile, ca, 0o644) == nil, "write %s", caFile)
		run("update-ca-certificates")
	}
	return trust, func() {
		_ = srv.Close()
		_ = os.Remove(caFile)
		run("update-ca-certificates", "--fresh")
	}
}
