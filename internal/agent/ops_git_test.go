package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const testRepo = "https://git.example.com/priya/shop.git"

// gitRemote is a repository on disk that stands in for testRepo, with a commit helper.
type gitRemote struct {
	t   *testing.T
	dir string
}

func newGitRemote(t *testing.T) *gitRemote {
	t.Helper()
	r := &gitRemote{t: t, dir: t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	return r
}

func (r *gitRemote) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Priya", "-c", "user.email=priya@example.com"}, args...)...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *gitRemote) commit(subject string, files map[string]string) string {
	r.t.Helper()
	for name, data := range files {
		if data == "" {
			r.git("rm", "--quiet", name)
			continue
		}
		mustWrite(r.t, filepath.Join(r.dir, name), data)
		r.git("add", name)
	}
	r.git("commit", "--quiet", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

// gitStack runs the agent's Git commands for real, with testRepo read from remote. Every command
// must be confined the way the real one is: the site user, https and SSH only, and its own key.
func gitStack(t *testing.T, remote *gitRemote) (*WebStack, *[]string) {
	t.Helper()
	w, sys := newTestStack(t)
	sys.users["s_shop"] = true
	sys.out["dpkg-query"] = dpkgInstalled(testOS.Packages(platform.CompGit)...)
	if err := os.MkdirAll(w.path(stack.HomeDir("shop")), 0o755); err != nil {
		t.Fatal(err)
	}
	var ran []string
	w.Proc = func(ctx context.Context, p Proc) ([]byte, error) {
		ran = append(ran, strings.Join(p.Args, " "))
		if p.Name != "git" || p.UID != os.Getuid() || !slices.Contains(p.Env, "GIT_ALLOW_PROTOCOL=https:ssh") ||
			!slices.Contains(p.Env, "GIT_TERMINAL_PROMPT=0") || !slices.ContainsFunc(p.Env, func(e string) bool {
			return strings.HasPrefix(e, "GIT_SSH_COMMAND=ssh -i "+stack.DeployKeyFile("shop")+" -o IdentitiesOnly=yes")
		}) {
			t.Errorf("git %v runs unconfined: %s %d %v", p.Args, p.Name, p.UID, p.Env)
		}
		env := append(slices.DeleteFunc(slices.Clone(p.Env), func(e string) bool { return strings.HasPrefix(e, "GIT_ALLOW_PROTOCOL=") }),
			"GIT_ALLOW_PROTOCOL=https:ssh:file", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url."+remote.dir+".insteadOf", "GIT_CONFIG_VALUE_0="+testRepo)
		cmd := exec.CommandContext(ctx, p.Name, p.Args...)
		cmd.Dir, cmd.Env, cmd.Stdout = p.Dir, env, p.Stdout
		var stderr strings.Builder
		cmd.Stderr = &stderr
		err := cmd.Run()
		return []byte(stderr.String()), err
	}
	return w, &ran
}

func TestDeployFetch(t *testing.T) {
	remote := newGitRemote(t)
	first := remote.commit("First version", map[string]string{"index.php": "<?php echo 1;", "old.php": "old"})
	w, ran := gitStack(t, remote)
	public := w.path(stack.DocRoot("shop"))
	mustWrite(t, public+"/index.php", "the panel's starter page")
	mustWrite(t, public+"/uploads/photo.jpg", "a visitor's upload")
	ctx := context.Background()
	p := agentproto.DeployParams{Slug: "shop", Kind: "php", Repo: testRepo, Branch: "main"}

	res, err := w.DeployFetch(ctx, p)
	if err != nil || res.Failed || res.Commit != first || res.Subject != "First version" {
		t.Fatalf("first deploy: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(public + "/index.php"); string(b) != "<?php echo 1;" {
		t.Fatalf("the repository's file did not replace the starter page: %q", b)
	}
	if !slices.Equal((*ran)[:2], []string{"init --quiet", "config -- remote.origin.url " + testRepo}) {
		t.Fatalf("ran %q", *ran)
	}

	mustWrite(t, public+"/index.php", "edited on the server")
	second := remote.commit("Second version", map[string]string{"index.php": "<?php echo 2;", "old.php": ""})
	*ran = nil
	res, err = w.DeployFetch(ctx, p)
	if err != nil || res.Failed || res.Commit != second || slices.Contains(*ran, "init --quiet") {
		t.Fatalf("second deploy: %+v %v, ran %q", res, err, *ran)
	}
	if b, _ := os.ReadFile(public + "/index.php"); string(b) != "<?php echo 2;" {
		t.Fatalf("a file changed on the server was not made to match the repository: %q", b)
	}
	if _, err := os.Stat(public + "/old.php"); !os.IsNotExist(err) {
		t.Fatal("a file deleted in the repository is still there")
	}
	if _, err := os.Stat(public + "/uploads/photo.jpg"); err != nil {
		t.Fatal("a file Git does not track was removed")
	}

	p.Branch = "nope"
	res, err = w.DeployFetch(ctx, p)
	if err != nil || !res.Failed || !strings.Contains(res.Output, "couldn't find remote ref") {
		t.Fatalf("a missing branch: %+v %v", res, err)
	}
}

func TestDeployFetchApp(t *testing.T) {
	remote := newGitRemote(t)
	remote.commit("App", map[string]string{"package.json": "{}"})
	w, _ := gitStack(t, remote)
	ctx := context.Background()
	p := agentproto.DeployParams{Slug: "shop", Kind: "node", Repo: testRepo, Branch: "main"}
	if _, err := w.DeployFetch(ctx, p); err == nil || !strings.Contains(err.Error(), "does not exist yet") {
		t.Fatalf("no app folder: %v", err)
	}
	mustWrite(t, w.path(stack.AppDir("shop")+"/server.js"), "starter")
	if res, err := w.DeployFetch(ctx, p); err != nil || res.Failed || !exists(w, stack.AppDir("shop")+"/package.json") {
		t.Fatalf("an app's code goes into its app folder: %+v %v", res, err)
	}
}

func TestDeployCheck(t *testing.T) {
	remote := newGitRemote(t)
	head := remote.commit("First", map[string]string{"a.txt": "a"})
	w, _ := gitStack(t, remote)
	ctx := context.Background()
	res, err := w.DeployCheck(ctx, agentproto.DeployParams{Slug: "shop", Repo: testRepo, Branch: "main"})
	if err != nil || res.Failed || res.Commit != head {
		t.Fatalf("check: %+v %v", res, err)
	}
	res, err = w.DeployCheck(ctx, agentproto.DeployParams{Slug: "shop", Repo: testRepo, Branch: "nope"})
	if err != nil || res.Failed || res.Commit != "" {
		t.Fatalf("a missing branch: %+v %v", res, err)
	}
	res, err = w.DeployCheck(ctx, agentproto.DeployParams{Slug: "shop", Repo: "https://git.example.com/priya/other.git", Branch: "main"})
	if err != nil || !res.Failed || res.Output == "" {
		t.Fatalf("an unreachable repository: %+v %v", res, err)
	}
	if _, err := w.DeployCheck(ctx, agentproto.DeployParams{Slug: "gone", Repo: testRepo, Branch: "main"}); err == nil {
		t.Fatal("a site without its system user was checked")
	}
}

func TestDeployKey(t *testing.T) {
	w, sys := newTestStack(t)
	sys.users["s_shop"] = true
	k, err := w.DeployKey("shop")
	if err != nil {
		t.Fatal(err)
	}
	pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(k.PublicKey))
	if err != nil || pub.Type() != ssh.KeyAlgoED25519 || comment != "skpanel-deploy-shop" {
		t.Fatalf("public key %q: %v", k.PublicKey, err)
	}
	private, err := os.ReadFile(w.path(stack.DeployKeyFile("shop")))
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(private)
	if err != nil || string(signer.PublicKey().Marshal()) != string(pub.Marshal()) {
		t.Fatalf("the private key does not match the public one: %v", err)
	}
	for path, mode := range map[string]os.FileMode{
		stack.DeployKeyDir("shop"):     0o750 | os.ModeDir,
		stack.DeployKeyFile("shop"):    0o640,
		stack.DeployKnownHosts("shop"): 0o660,
	} {
		if st, err := os.Stat(w.path(path)); err != nil || st.Mode() != mode {
			t.Errorf("%s: %v %v, want %v", path, st.Mode(), err, mode)
		}
	}
	again, err := w.DeployKey("shop")
	if err != nil || again != k {
		t.Fatalf("the key changed: %q %v", again.PublicKey, err)
	}
	if _, err := w.DeployKey("gone"); err == nil {
		t.Fatal("a key made for a site without its system user")
	}

	if err := w.DeployForget("shop"); err != nil || exists(w, stack.DeployKeyDir("shop")) {
		t.Fatalf("forget: %v", err)
	}
	renewed, err := w.DeployKey("shop")
	if err != nil || renewed == k {
		t.Fatalf("a forgotten key came back: %v", err)
	}
}

func TestDeployParams(t *testing.T) {
	good := deployRepoParams{Slug: "shop", Kind: "php", Repo: testRepo, Branch: "main"}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []deployRepoParams{
		{Slug: "Shop", Repo: testRepo, Branch: "main"},
		{Slug: "shop", Kind: "ruby", Repo: testRepo, Branch: "main"},
		{Slug: "shop", Repo: "https://Git.example.com/priya/shop.git", Branch: "main"},
		{Slug: "shop", Repo: "file:///etc", Branch: "main"},
		{Slug: "shop", Repo: testRepo, Branch: "--upload-pack=x"},
		{Slug: "shop", Repo: testRepo},
	} {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
	if (deploySiteParams{Slug: "shop", Repo: testRepo}).Validate() == nil {
		t.Error("a key request with a repository accepted")
	}
}
