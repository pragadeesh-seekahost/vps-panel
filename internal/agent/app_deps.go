package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// depStep is one command that installs a website's packages, run as the site user in its code folder.
type depStep struct {
	name string
	args []string
	env  []string
}

// errDepsFailed means a step's output, already in the log, says what went wrong.
var errDepsFailed = errors.New("installing the packages failed")

// AppDeps installs a website's packages: npm (then the build) for Node.js, pip for Python and
// Composer for PHP. Each command runs only when the one before it worked.
func (w *WebStack) AppDeps(ctx context.Context, p agentproto.AppParams) (agentproto.CommandOutput, error) {
	uid, gid, err := w.siteUser(p.Slug)
	if err != nil {
		return agentproto.CommandOutput{}, err
	}
	dir := stack.CodeDir(p.Slug, p.Kind)
	if _, err := os.Stat(w.path(dir)); err != nil {
		return agentproto.CommandOutput{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the website's code folder does not exist yet"}
	}
	if err := w.requireFree(stack.HomeDir(p.Slug), spaceAppDeps, "install the website's packages"); err != nil {
		return agentproto.CommandOutput{}, err
	}
	var log strings.Builder
	var steps []depStep
	switch p.Kind {
	case "node":
		steps, err = w.npmSteps(ctx, p, &log)
	case "python":
		steps, err = w.pipSteps(ctx, p, uid, gid, &log)
	case "php":
		steps, err = w.composerSteps(ctx, p, &log)
	default:
		return agentproto.CommandOutput{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "only Node.js, Python and PHP websites have packages to install"}
	}
	if errors.Is(err, errDepsFailed) {
		return agentproto.CommandOutput{Output: log.String(), Failed: true}, nil
	}
	if err != nil {
		return agentproto.CommandOutput{}, err
	}
	for _, st := range steps {
		var out bytes.Buffer
		stderr, err := w.proc(ctx, Proc{Name: st.name, Args: st.args, UID: uid, GID: gid, Dir: w.path(dir), Env: st.env, Stdout: &out})
		logCommand(&log, st.name, st.args, append(out.Bytes(), stderr...), err)
		if err != nil {
			return agentproto.CommandOutput{Output: log.String(), Failed: true}, nil
		}
	}
	return agentproto.CommandOutput{Output: log.String()}, nil
}

func logCommand(log *strings.Builder, name string, args []string, out []byte, err error) {
	log.WriteString("$ " + filepath.Base(name) + " " + strings.Join(args, " ") + "\n")
	log.Write(tailBytes(out, 12000))
	if err != nil {
		log.WriteString("\n" + err.Error())
	}
	log.WriteString("\n")
}

func siteEnv(slug string, extra ...string) []string {
	home := stack.HomeDir(slug)
	return append([]string{"HOME=" + home, "USER=" + stack.SystemUser(slug), "LANG=C.UTF-8", "CI=1"}, extra...)
}

// npmSteps installs a Node.js app's packages, then builds it with the app's own variables (Next.js
// and Nuxt bake some into the build); npm skips the build when package.json has no build script.
func (w *WebStack) npmSteps(ctx context.Context, p agentproto.AppParams, log *strings.Builder) ([]depStep, error) {
	if err := w.ensureNode(ctx, p.Version); err != nil {
		return nil, err
	}
	if _, err := os.Stat(w.path(stack.AppDir(p.Slug) + "/package.json")); err != nil {
		log.WriteString("There is no package.json in the app folder, so there is nothing to install.\n")
		return nil, nil
	}
	home := stack.HomeDir(p.Slug)
	env := siteEnv(p.Slug, "PATH="+stack.NodeDir(p.Version)+"/bin:/usr/local/bin:/usr/bin:/bin", "npm_config_cache="+home+"/tmp/.npm", "npm_config_update_notifier=false")
	appEnv, err := os.ReadFile(w.path(stack.AppEnvFile(p.Slug)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading the app's environment variables: %w", err)
	}
	npm := stack.NodeDir(p.Version) + "/bin/npm"
	return []depStep{
		{npm, []string{"install", "--no-audit", "--no-fund"}, env},
		{npm, []string{"run", "build", "--if-present"}, append(stack.ParseAppEnv(appEnv), env...)},
	}, nil
}

func (w *WebStack) pipSteps(ctx context.Context, p agentproto.AppParams, uid, gid int, log *strings.Builder) ([]depStep, error) {
	if err := w.ensureAppPython(ctx, p.Version); err != nil {
		return nil, err
	}
	made, out, err := w.ensureVenv(ctx, p.Slug, p.Version, uid, gid)
	if made {
		logCommand(log, stack.PythonBin(p.Version), venvArgs, out, err)
		if err != nil {
			return nil, errDepsFailed
		}
	}
	if _, err := os.Stat(w.path(stack.AppDir(p.Slug) + "/requirements.txt")); err != nil {
		log.WriteString("There is no requirements.txt in the app folder, so there is nothing to install.\n")
		return nil, nil
	}
	home, venv := stack.HomeDir(p.Slug), stack.AppVenv(p.Slug)
	env := siteEnv(p.Slug, "PATH="+venv+"/bin:/usr/local/bin:/usr/bin:/bin", "VIRTUAL_ENV="+venv, "PIP_CACHE_DIR="+home+"/tmp/.pip-cache", "PIP_DISABLE_PIP_VERSION_CHECK=1")
	return []depStep{{venv + "/bin/pip", []string{"install", "--no-input", "-r", "requirements.txt"}, env}}, nil
}

// composerSteps installs a PHP site's packages with the site's own PHP version, without the
// packages only developers need.
func (w *WebStack) composerSteps(ctx context.Context, p agentproto.AppParams, log *strings.Builder) ([]depStep, error) {
	if _, err := os.Stat(w.path(stack.DocRoot(p.Slug) + "/composer.json")); err != nil {
		log.WriteString("There is no composer.json in the web folder, so there is nothing to install.\n")
		return nil, nil
	}
	if _, err := w.ensureComposer(ctx); err != nil {
		return nil, err
	}
	home := stack.HomeDir(p.Slug)
	env := siteEnv(p.Slug, "PATH="+stack.PHPBinDir(p.Version)+":"+stack.ToolsBinDir+":/usr/local/bin:/usr/bin:/bin", "COMPOSER_HOME="+home+"/tmp/.composer", "COMPOSER_NO_INTERACTION=1")
	return []depStep{{stack.ToolsBinDir + "/composer", []string{"install", "--no-dev", "--no-interaction", "--no-progress", "--prefer-dist", "--optimize-autoloader"}, env}}, nil
}
