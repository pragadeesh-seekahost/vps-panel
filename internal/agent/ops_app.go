package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

const nodeStarter = `// A starter app from the panel. Replace it with your own: upload your code
// to this folder, install its dependencies from the App tab and set the
// start command there. The app must listen on the port in PORT.
const http = require("http");

const port = process.env.PORT || 3000;
http
  .createServer((req, res) => {
    res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
    res.end("<!doctype html><title>App ready</title><h1>Your Node.js app is running</h1><p>Node " + process.version + "</p>");
  })
  .listen(port, "127.0.0.1", () => console.log("Listening on port " + port));
`

const pythonStarter = `# A starter app from the panel. Replace it with your own: upload your code
# to this folder, list its packages in requirements.txt, install them from
# the App tab and set the start command there (for example
# "gunicorn app:app" or "uvicorn main:app --port $PORT"). The app must
# listen on 127.0.0.1 and the port in PORT.
import os
import sys
from wsgiref.simple_server import make_server


def app(environ, start_response):
    start_response("200 OK", [("Content-Type", "text/html; charset=utf-8")])
    version = sys.version.split()[0]
    return [f"<!doctype html><title>App ready</title><h1>Your Python app is running</h1><p>Python {version}</p>".encode()]


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8000"))
    print(f"Listening on port {port}", flush=True)
    make_server("127.0.0.1", port, app).serve_forever()
`

func writeStarter(dir, kind, slug string, uid, gid int) error {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return err
	}
	files := map[string]string{"server.js": nodeStarter, "package.json": "{\n  \"name\": \"" + slug + "\",\n  \"private\": true,\n  \"scripts\": {\n    \"start\": \"node server.js\"\n  }\n}\n"}
	if kind == "python" {
		files = map[string]string{"app.py": pythonStarter, "requirements.txt": "# One package per line, for example:\n# flask\n# gunicorn\n"}
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return err
		}
		if err := os.Lchown(p, uid, gid); err != nil {
			return err
		}
	}
	return nil
}

func (w *WebStack) uptime() (time.Duration, error) {
	if w.Uptime != nil {
		return w.Uptime()
	}
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	f, _, _ := strings.Cut(string(b), " ")
	sec, err := strconv.ParseFloat(f, 64)
	return time.Duration(sec * float64(time.Second)), err
}

func (w *WebStack) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *WebStack) systemctl(ctx context.Context, args ...string) ([]byte, error) {
	return w.run(ctx, "systemctl", args...)
}

func (w *WebStack) appEnabled(ctx context.Context, slug string) bool {
	out, _ := w.systemctl(ctx, "is-enabled", stack.AppUnit(slug)+".service")
	return strings.TrimSpace(string(out)) == "enabled"
}

func (w *WebStack) applyApp(ctx context.Context, s agentproto.SiteSpec, uid, gid int) error {
	if err := w.prepareAppDir(ctx, s, uid, gid); err != nil {
		return err
	}
	files, err := w.appFiles(s)
	if err != nil {
		return err
	}
	// Start scripts are readable by their own site only; environment files (secrets) by root only,
	// as systemd reads them before switching to the site's user.
	if err := os.MkdirAll(w.path(stack.AppConfDir), 0o711); err != nil {
		return err
	}
	if err := os.Chmod(w.path(stack.AppConfDir), 0o711); err != nil {
		return err
	}
	_, statErr := os.Stat(w.path(stack.AppUnitFile(s.Slug)))
	unitExisted := statErr == nil
	txn := &fileTxn{root: w.Root}
	changed, err := w.writeAppUnit(ctx, txn, s.Slug, gid, files)
	if err != nil {
		_ = txn.Rollback()
		return err
	}
	if _, err, _ := w.loadAppGuard(ctx); err != nil {
		return err
	}
	return w.startApp(ctx, s.Slug, unitExisted, changed)
}

func (w *WebStack) prepareAppDir(ctx context.Context, s agentproto.SiteSpec, uid, gid int) error {
	dir := w.path(stack.AppDir(s.Slug))
	created, err := ensureDir(dir, uid, gid, 0o750)
	if err != nil {
		return err
	}
	if created {
		if err := writeStarter(dir, s.Kind, s.Slug, uid, gid); err != nil {
			return err
		}
	}
	if s.Kind != "python" {
		return nil
	}
	if _, out, err := w.ensureVenv(ctx, s.Slug, s.App.Version, uid, gid); err != nil {
		return cmdError("creating the Python virtual environment", out, err)
	}
	return nil
}

// ensureVenv makes the app's virtual environment with the app's Python when there is none, or when
// the one there belongs to another Python: the app's version changed, or it was uploaded from
// elsewhere. Making it again empties it, so the app's packages are then installed again.
func (w *WebStack) ensureVenv(ctx context.Context, slug, version string, uid, gid int) (made bool, out []byte, err error) {
	venv := stack.AppVenv(slug)
	python := stack.PythonBin(version)
	_, pipErr := os.Stat(w.path(venv + "/bin/pip"))
	if home, ok := venvHome(w.path(venv)); ok && home == filepath.Dir(python) && pipErr == nil {
		return false, nil, nil
	}
	var stdout bytes.Buffer
	stderr, err := w.proc(ctx, Proc{Name: python, Args: venvArgs, UID: uid, GID: gid, Dir: w.path(stack.AppDir(slug)),
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + stack.HomeDir(slug), "LANG=C.UTF-8"}, Stdout: &stdout})
	return true, append(stdout.Bytes(), stderr...), err
}

var venvArgs = []string{"-m", "venv", "--clear", ".venv"}

func (w *WebStack) writeAppUnit(ctx context.Context, txn *fileTxn, slug string, gid int, files []desiredFile) (bool, error) {
	changed := false
	for _, f := range files {
		c, err := txn.Write(f.Path, f.Data, f.Mode)
		if err != nil {
			return false, err
		}
		changed = changed || c
	}
	if err := os.Chown(w.path(stack.AppStartFile(slug)), w.rootUID, gid); err != nil {
		return false, err
	}
	if err := os.Chmod(w.path(stack.AppStartFile(slug)), 0o640); err != nil {
		return false, err
	}
	if err := os.Chmod(w.path(stack.AppEnvFile(slug)), 0o600); err != nil {
		return false, err
	}
	if changed {
		if out, err := w.systemctl(ctx, "daemon-reload"); err != nil {
			return false, cmdError("reloading systemd", out, err)
		}
	}
	return changed, nil
}

func (w *WebStack) startApp(ctx context.Context, slug string, existed, changed bool) error {
	unit := stack.AppUnit(slug) + ".service"
	switch {
	case !existed:
		if out, err := w.systemctl(ctx, "enable", "--now", unit); err != nil {
			return cmdError("starting the app", out, err)
		}
	case !w.appEnabled(ctx, slug):
	case changed:
		if out, err := w.systemctl(ctx, "restart", unit); err != nil {
			return cmdError("restarting the app", out, err)
		}
	default:
		if out, err := w.systemctl(ctx, "start", unit); err != nil {
			return cmdError("starting the app", out, err)
		}
	}
	return nil
}

func (w *WebStack) appFiles(s agentproto.SiteSpec) ([]desiredFile, error) {
	unit, err := stack.RenderAppUnit(s, w.host())
	if err != nil {
		return nil, err
	}
	return []desiredFile{
		{Path: stack.AppEnvFile(s.Slug), Data: stack.RenderAppEnv(*s.App), Mode: 0o600},
		{Path: stack.AppStartFile(s.Slug), Data: stack.RenderAppStart(s), Mode: 0o640},
		{Path: stack.AppUnitFile(s.Slug), Data: unit, Mode: 0o644},
	}, nil
}

func (w *WebStack) removeApp(ctx context.Context, slug string) {
	unit := w.path(stack.AppUnitFile(slug))
	if _, err := os.Stat(unit); err != nil {
		return
	}
	_, _ = w.systemctl(ctx, "disable", "--now", stack.AppUnit(slug)+".service")
	_ = os.Remove(unit)
	_ = os.Remove(w.path(stack.AppEnvFile(slug)))
	_ = os.Remove(w.path(stack.AppStartFile(slug)))
	_ = os.Remove(w.path(stack.SiteShellFile(slug)))
	_, _ = w.systemctl(ctx, "daemon-reload")
	_, _ = w.syncAppGuard(ctx)
}

type appParams agentproto.AppParams

func (p appParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	switch p.Action {
	case "", "start", "stop", "restart":
	default:
		return errors.New("action must be start, stop or restart")
	}
	switch p.Kind {
	case "":
	case "python":
		if _, ok := stack.PythonReleases[p.Version]; !ok && p.Version != stack.ServerPython {
			return errors.New("unknown Python version")
		}
	case "node":
		if _, ok := stack.NodeReleases[p.Version]; !ok {
			return errors.New("unknown Node.js version")
		}
	default:
		return errors.New("kind must be node or python")
	}
	if p.Lines < 0 || p.Lines > 2000 {
		return errors.New("lines must be 0-2000")
	}
	return nil
}

func (w *WebStack) appExists(slug string) error {
	if _, err := os.Stat(w.path(stack.AppUnitFile(slug))); err != nil {
		return &agentproto.Error{Code: agentproto.CodeNotFound, Message: "this site has no app yet"}
	}
	return nil
}

func (w *WebStack) AppControl(ctx context.Context, slug, action string) error {
	if err := w.appExists(slug); err != nil {
		return err
	}
	unit := stack.AppUnit(slug) + ".service"
	var args []string
	switch action {
	case "start":
		args = []string{"enable", "--now", unit}
	case "stop":
		args = []string{"disable", "--now", unit}
	case "restart":
		if out, err := w.systemctl(ctx, "enable", unit); err != nil {
			return cmdError("enabling the app", out, err)
		}
		args = []string{"restart", unit}
	}
	if out, err := w.systemctl(ctx, args...); err != nil {
		return cmdError(action+" the app", out, err)
	}
	return nil
}

func (w *WebStack) AppStatus(ctx context.Context, slug string) agentproto.AppStatus {
	st := agentproto.AppStatus{Active: "inactive"}
	if w.appExists(slug) != nil {
		return st
	}
	st.Exists = true
	// Ubuntu 22.04's systemd 249 lacks --timestamp=unix.
	out, _ := w.systemctl(ctx, "show", stack.AppUnit(slug)+".service", "--property=ActiveState,SubState,UnitFileState,MemoryCurrent,NRestarts,ActiveEnterTimestampMonotonic")
	var enteredUS int64
	for line := range strings.SplitSeq(string(out), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "ActiveState":
			st.Active = v
		case "SubState":
			st.Sub = v
		case "UnitFileState":
			st.Enabled = v == "enabled"
		case "MemoryCurrent":
			st.MemoryBytes, _ = strconv.ParseInt(v, 10, 64)
		case "NRestarts":
			st.Restarts, _ = strconv.Atoi(v)
		case "ActiveEnterTimestampMonotonic":
			enteredUS, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	if st.Active == "active" && enteredUS > 0 {
		if up, err := w.uptime(); err == nil {
			running := up - time.Duration(enteredUS)*time.Microsecond
			if running >= 0 {
				st.Since = w.now().Add(-running).UTC().Truncate(time.Second)
			}
		}
	}
	return st
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func (w *WebStack) AppLog(ctx context.Context, slug string, lines int) (agentproto.AppLogResult, error) {
	res := agentproto.AppLogResult{Lines: []string{}}
	if err := w.appExists(slug); err != nil {
		return res, err
	}
	if lines == 0 {
		lines = 200
	}
	out, err := w.run(ctx, "journalctl", "-u", stack.AppUnit(slug)+".service", "-n", strconv.Itoa(lines), "--no-pager", "-o", "short-iso", "--no-hostname")
	if err != nil {
		return res, cmdError("reading the app's log", out, err)
	}
	for line := range strings.SplitSeq(strings.TrimRight(string(out), "\n"), "\n") {
		if line != "" && !strings.HasPrefix(line, "-- ") {
			res.Lines = append(res.Lines, ansiRe.ReplaceAllString(line, ""))
		}
	}
	return res, nil
}

func (w *WebStack) AppDeps(ctx context.Context, p agentproto.AppParams) (agentproto.CommandOutput, error) {
	uid, gid, err := w.siteUser(p.Slug)
	if err != nil {
		return agentproto.CommandOutput{}, err
	}
	home := stack.HomeDir(p.Slug)
	dir := stack.AppDir(p.Slug)
	if _, err := os.Stat(w.path(dir)); err != nil {
		return agentproto.CommandOutput{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "the app folder does not exist yet"}
	}
	if err := w.requireFree(home, spaceAppDeps, "install the app's packages"); err != nil {
		return agentproto.CommandOutput{}, err
	}
	env := []string{"HOME=" + home, "USER=" + stack.SystemUser(p.Slug), "LANG=C.UTF-8", "CI=1"}
	// Each step runs only when the one before it worked. A Node.js app is built after its packages are
	// installed, with the app's own variables (Next.js and Nuxt bake some into the build); npm skips the
	// build when package.json has no build script.
	type step struct {
		name string
		args []string
		env  []string
	}
	var steps []step
	var log strings.Builder
	switch p.Kind {
	case "node":
		if err := w.ensureNode(ctx, p.Version); err != nil {
			return agentproto.CommandOutput{}, err
		}
		if _, err := os.Stat(w.path(dir + "/package.json")); err != nil {
			return agentproto.CommandOutput{Output: "There is no package.json in the app folder, so there is nothing to install.\n"}, nil
		}
		env = append(env, "PATH="+stack.NodeDir(p.Version)+"/bin:/usr/local/bin:/usr/bin:/bin", "npm_config_cache="+home+"/tmp/.npm", "npm_config_update_notifier=false")
		appEnv, err := os.ReadFile(w.path(stack.AppEnvFile(p.Slug)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return agentproto.CommandOutput{}, fmt.Errorf("reading the app's environment variables: %w", err)
		}
		npm := stack.NodeDir(p.Version) + "/bin/npm"
		steps = []step{
			{npm, []string{"install", "--no-audit", "--no-fund"}, env},
			{npm, []string{"run", "build", "--if-present"}, append(stack.ParseAppEnv(appEnv), env...)},
		}
	default:
		if err := w.ensureAppPython(ctx, p.Version); err != nil {
			return agentproto.CommandOutput{}, err
		}
		made, out, err := w.ensureVenv(ctx, p.Slug, p.Version, uid, gid)
		if made {
			log.WriteString("$ " + filepath.Base(stack.PythonBin(p.Version)) + " " + strings.Join(venvArgs, " ") + "\n")
			log.Write(tailBytes(out, 12000))
			if err != nil {
				log.WriteString("\n" + err.Error() + "\n")
				return agentproto.CommandOutput{Output: log.String(), Failed: true}, nil
			}
			log.WriteString("\n")
		}
		if _, err := os.Stat(w.path(dir + "/requirements.txt")); err != nil {
			log.WriteString("There is no requirements.txt in the app folder, so there is nothing to install.\n")
			return agentproto.CommandOutput{Output: log.String()}, nil
		}
		venv := stack.AppVenv(p.Slug)
		env = append(env, "PATH="+venv+"/bin:/usr/local/bin:/usr/bin:/bin", "VIRTUAL_ENV="+venv, "PIP_CACHE_DIR="+home+"/tmp/.pip-cache", "PIP_DISABLE_PIP_VERSION_CHECK=1")
		steps = append(steps, step{venv + "/bin/pip", []string{"install", "--no-input", "-r", "requirements.txt"}, env})
	}
	for _, st := range steps {
		var out bytes.Buffer
		stderr, err := w.proc(ctx, Proc{Name: st.name, Args: st.args, UID: uid, GID: gid, Dir: w.path(dir), Env: st.env, Stdout: &out})
		log.WriteString("$ " + filepath.Base(st.name) + " " + strings.Join(st.args, " ") + "\n")
		log.Write(tailBytes(append(out.Bytes(), stderr...), 12000))
		if err != nil {
			log.WriteString("\n" + err.Error() + "\n")
			return agentproto.CommandOutput{Output: log.String(), Failed: true}, nil
		}
		log.WriteString("\n")
	}
	return agentproto.CommandOutput{Output: log.String()}, nil
}

func registerAppOps(s *Server, w *WebStack) {
	s.Register(Op{Name: agentproto.OpAppControl, Timeout: 2 * time.Minute, Handle: Typed(func(ctx context.Context, p appParams) (struct{}, error) {
		return struct{}{}, w.AppControl(ctx, p.Slug, p.Action)
	})})
	s.Register(Op{Name: agentproto.OpAppStatus, Handle: Typed(func(ctx context.Context, p appParams) (agentproto.AppStatus, error) {
		return w.AppStatus(ctx, p.Slug), nil
	})})
	s.Register(Op{Name: agentproto.OpAppLog, Handle: Typed(func(ctx context.Context, p appParams) (agentproto.AppLogResult, error) {
		return w.AppLog(ctx, p.Slug, p.Lines)
	})})
	s.Register(Op{Name: agentproto.OpAppDeps, Timeout: 25 * time.Minute, Handle: Typed(func(ctx context.Context, p appParams) (agentproto.CommandOutput, error) {
		return w.AppDeps(ctx, agentproto.AppParams(p))
	})})
}
