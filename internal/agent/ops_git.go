package agent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/gitrepo"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

var gitMu sync.Mutex

func (w *WebStack) ensureGit(ctx context.Context) error {
	gitMu.Lock()
	defer gitMu.Unlock()
	return w.ensurePackages(ctx, platform.CompGit, spaceGit, "install Git")
}

// ensureDeployKey makes the website's deploy key the first time and returns its public half. The
// key's folder is root's: the site's group may read the key and add hosts it meets to
// known_hosts, but cannot put another key in its place.
func (w *WebStack) ensureDeployKey(slug string, gid int) (string, error) {
	if _, err := ensureDir(w.path(stack.DeployDir), w.rootUID, -1, 0o755); err != nil {
		return "", err
	}
	if _, err := ensureDir(w.path(stack.DeployKeyDir(slug)), w.rootUID, gid, 0o750); err != nil {
		return "", err
	}
	hosts := w.path(stack.DeployKnownHosts(slug))
	f, err := os.OpenFile(hosts, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o660)
	if err != nil {
		return "", err
	}
	f.Close()
	if err := setOwner(hosts, w.rootUID, gid, 0o660); err != nil {
		return "", err
	}
	key := w.path(stack.DeployKeyFile(slug))
	if pub, err := os.ReadFile(key + ".pub"); err == nil {
		if _, err := os.Stat(key); err == nil {
			return strings.TrimSpace(string(pub)), nil
		}
	}
	private, public, err := newDeployKey("skpanel-deploy-" + slug)
	if err != nil {
		return "", err
	}
	if err := atomicfile.Write(key, private, 0o640); err != nil {
		return "", err
	}
	if err := setOwner(key, w.rootUID, gid, 0o640); err != nil {
		return "", err
	}
	if err := atomicfile.Write(key+".pub", public, 0o644); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(public)), nil
}

func setOwner(path string, uid, gid int, mode fs.FileMode) error {
	if err := os.Chown(path, uid, gid); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func newDeployKey(comment string) (private, public []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return nil, nil, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, nil, err
	}
	public = append(bytes.TrimSuffix(ssh.MarshalAuthorizedKey(sshPub), []byte("\n")), []byte(" "+comment+"\n")...)
	return pem.EncodeToMemory(block), public, nil
}

func (w *WebStack) DeployKey(slug string) (agentproto.DeployKey, error) {
	_, gid, err := w.siteUser(slug)
	if err != nil {
		return agentproto.DeployKey{}, err
	}
	pub, err := w.ensureDeployKey(slug, gid)
	return agentproto.DeployKey{PublicKey: pub}, err
}

// DeployForget removes the website's deploy key and the hosts it trusted.
func (w *WebStack) DeployForget(slug string) error {
	return os.RemoveAll(w.path(stack.DeployKeyDir(slug)))
}

// git runs Git as the site user with only its own deploy key and the hosts it has met. It may
// reach repositories over https and SSH only, so a repository's submodules cannot point Git at
// local files or other programs.
func (w *WebStack) git(ctx context.Context, slug string, uid, gid int, dir string, args ...string) ([]byte, error) {
	sshCmd := "ssh -i " + stack.DeployKeyFile(slug) + " -o IdentitiesOnly=yes -o IdentityAgent=none -o BatchMode=yes" +
		" -o ConnectTimeout=20 -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=" + stack.DeployKnownHosts(slug) +
		" -o GlobalKnownHostsFile=/dev/null"
	// A Git host that stops sending for 30 seconds ends the command rather than holding the website's deploys.
	env := siteEnv(slug, "PATH=/usr/bin:/bin", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=https:ssh", "GIT_SSH_COMMAND="+sshCmd,
		"GIT_HTTP_LOW_SPEED_LIMIT=1000", "GIT_HTTP_LOW_SPEED_TIME=30")
	var out bytes.Buffer
	stderr, err := w.proc(ctx, Proc{Name: "git", Args: args, UID: uid, GID: gid, Dir: w.path(dir), Env: env, Stdout: &out})
	return append(out.Bytes(), stderr...), err
}

func (w *WebStack) prepareGit(ctx context.Context, slug string) (uid, gid int, err error) {
	if uid, gid, err = w.siteUser(slug); err != nil {
		return 0, 0, err
	}
	if err = w.ensureGit(ctx); err != nil {
		return 0, 0, err
	}
	_, err = w.ensureDeployKey(slug, gid)
	return uid, gid, err
}

// DeployCheck asks the repository which commit the branch points to, without fetching anything.
// The commit is empty when the repository has no such branch.
func (w *WebStack) DeployCheck(ctx context.Context, p agentproto.DeployParams) (agentproto.DeployResult, error) {
	uid, gid, err := w.prepareGit(ctx, p.Slug)
	if err != nil {
		return agentproto.DeployResult{}, err
	}
	out, err := w.git(ctx, p.Slug, uid, gid, stack.HomeDir(p.Slug), "ls-remote", "--", p.Repo, "refs/heads/"+p.Branch)
	res := agentproto.DeployResult{Output: string(tailBytes(out, 4000))}
	if err != nil {
		res.Failed = true
		return res, nil
	}
	res.Commit, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\t")
	return res, nil
}

// DeployFetch puts the branch's latest commit in the website's code folder. Files Git tracks are
// made to match it; files it does not (uploads, .env, node_modules) are left alone.
func (w *WebStack) DeployFetch(ctx context.Context, p agentproto.DeployParams) (agentproto.DeployResult, error) {
	dir := stack.CodeDir(p.Slug, p.Kind)
	if _, err := os.Stat(w.path(dir)); err != nil {
		return agentproto.DeployResult{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the website's code folder does not exist yet"}
	}
	if err := w.requireFree(stack.HomeDir(p.Slug), spaceDeploy, "get the code"); err != nil {
		return agentproto.DeployResult{}, err
	}
	uid, gid, err := w.prepareGit(ctx, p.Slug)
	if err != nil {
		return agentproto.DeployResult{}, err
	}
	remote := "refs/remotes/origin/" + p.Branch
	steps := [][]string{
		{"config", "--", "remote.origin.url", p.Repo},
		{"config", "--", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"},
		{"fetch", "--no-tags", "--prune", "origin", "--", "+refs/heads/" + p.Branch + ":" + remote},
		{"checkout", "--force", "-B", p.Branch, remote, "--"},
	}
	if _, err := os.Stat(w.path(dir + "/.git")); errors.Is(err, fs.ErrNotExist) {
		steps = append([][]string{{"init", "--quiet"}}, steps...)
	}
	var log strings.Builder
	run := func(args ...string) ([]byte, error) {
		out, err := w.git(ctx, p.Slug, uid, gid, dir, args...)
		logCommand(&log, "git", args, out, err)
		return out, err
	}
	for _, args := range steps {
		if _, err := run(args...); err != nil {
			return agentproto.DeployResult{Output: log.String(), Failed: true}, nil
		}
	}
	if _, err := os.Stat(w.path(dir + "/.gitmodules")); err == nil {
		if _, err := run("submodule", "update", "--init", "--recursive", "--force"); err != nil {
			return agentproto.DeployResult{Output: log.String(), Failed: true}, nil
		}
	}
	head, err := w.git(ctx, p.Slug, uid, gid, dir, "log", "-1", "--format=%H%n%s")
	if err != nil {
		logCommand(&log, "git", []string{"log", "-1"}, head, err)
		return agentproto.DeployResult{Output: log.String(), Failed: true}, nil
	}
	commit, subject, _ := strings.Cut(strings.TrimSpace(string(head)), "\n")
	return agentproto.DeployResult{Output: log.String(), Commit: commit, Subject: subject}, nil
}

type deploySiteParams agentproto.DeployParams

func (p deploySiteParams) Validate() error {
	if p.Kind != "" || p.Repo != "" || p.Branch != "" {
		return errors.New("only slug is expected")
	}
	return stack.ValidSlug(p.Slug)
}

type deployRepoParams agentproto.DeployParams

func (p deployRepoParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	switch p.Kind {
	case "", "php", "static", "node", "python":
	default:
		return errors.New("unknown kind")
	}
	if p.Repo != gitrepo.Normalize(p.Repo) {
		return errors.New("repo must be normalized")
	}
	if err := gitrepo.ValidURL(p.Repo); err != nil {
		return err
	}
	return gitrepo.ValidBranch(p.Branch)
}

func registerDeployOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpDeployKey, Timeout: 30 * time.Second, Handle: Typed(func(_ context.Context, p deploySiteParams) (agentproto.DeployKey, error) {
		return w.DeployKey(p.Slug)
	})})
	s.Register(Op{Name: agentproto.OpDeployForget, Handle: Typed(func(_ context.Context, p deploySiteParams) (struct{}, error) {
		return struct{}{}, w.DeployForget(p.Slug)
	})})
	s.Register(Op{Name: agentproto.OpDeployCheck, Timeout: 10 * time.Minute, Handle: Typed(func(ctx context.Context, p deployRepoParams) (agentproto.DeployResult, error) {
		return w.DeployCheck(ctx, agentproto.DeployParams(p))
	})})
	s.Register(Op{Name: agentproto.OpDeployFetch, Timeout: 20 * time.Minute, Handle: Typed(func(ctx context.Context, p deployRepoParams) (agentproto.DeployResult, error) {
		return w.DeployFetch(ctx, agentproto.DeployParams(p))
	})})
}
