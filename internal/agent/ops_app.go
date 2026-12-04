package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// Node.js and Python apps: the runtime, a starter app, the systemd service
// that keeps the app running as the site's user, and the controls.

var (
	nodeMu   sync.Mutex
	pythonMu sync.Mutex
)

// ensureNode installs a pinned Node.js release if it is missing, checking
// the download against its published SHA-256.
func (w *WebStack) ensureNode(ctx context.Context, major string) error {
	rel, ok := stack.NodeReleases[major]
	if !ok {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "unknown Node.js version " + major}
	}
	nodeMu.Lock()
	defer nodeMu.Unlock()
	dir := w.path(stack.NodeDir(major))
	if _, err := os.Stat(filepath.Join(dir, "bin", "node")); err == nil {
		return nil
	}
	sum, ok := rel.SHA256[runtime.GOARCH]
	if !ok {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "Node.js is not available for " + runtime.GOARCH}
	}
	name := fmt.Sprintf("node-v%s-linux-%s.tar.xz", rel.Version, stack.NodeArch(runtime.GOARCH))
	if err := w.requireFree(stack.NodeDir(major), spaceNode, "install Node.js "+major); err != nil {
		return err
	}
	body, err := w.fetch(ctx, "https://nodejs.org/dist/v"+rel.Version+"/"+name, 200<<20)
	if err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading Node.js failed: " + err.Error()}
	}
	got := sha256.Sum256(body)
	if hex.EncodeToString(got[:]) != sum {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded Node.js did not match its published checksum, so it was not used"}
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".node-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, name)
	if err := os.WriteFile(archive, body, 0o600); err != nil {
		return err
	}
	out := filepath.Join(tmp, "node")
	if err := os.Mkdir(out, 0o755); err != nil {
		return err
	}
	if o, err := w.run(ctx, "tar", "-xJf", archive, "-C", out, "--strip-components=1", "--no-same-owner"); err != nil {
		return cmdError("unpacking Node.js", o, err)
	}
	if _, err := os.Stat(filepath.Join(out, "bin", "node")); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the Node.js archive has no bin/node"}
	}
	return os.Rename(out, dir)
}

// ensurePython installs what Python apps need (venv and pip) if missing.
func (w *WebStack) ensurePython(ctx context.Context) error {
	pythonMu.Lock()
	defer pythonMu.Unlock()
	want := w.OS.Packages(platform.CompPythonApps)
	pk := w.packages(ctx, want...)
	missing := false
	for _, name := range want {
		missing = missing || !pk[name].Installed
	}
	if !missing {
		return nil
	}
	if err := w.requireFree("/", spacePython, "install Python for apps"); err != nil {
		return err
	}
	w.aptMu.Lock()
	defer w.aptMu.Unlock()
	var log bytes.Buffer
	step := logStep(&log, 2000)
	pm := w.pkgs()
	if err := pm.Refresh(ctx, step); err != nil {
		return err
	}
	return pm.Install(ctx, step, want...)
}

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

// writeStarter puts a starter app into an empty app folder.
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

// uptime is how long the server has been up, from /proc/uptime. It counts
// like systemd's monotonic timestamps (servers do not suspend).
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

// ensureRuntime installs the app's Node.js or Python. It runs before the
// configuration lock is taken (it may download or use apt for minutes).
func (w *WebStack) ensureRuntime(ctx context.Context, s agentproto.SiteSpec) error {
	if !stack.IsAppKind(s.Kind) {
		return nil
	}
	if err := w.ensureAppGuardTool(ctx); err != nil {
		return err
	}
	switch s.Kind {
	case "node":
		return w.ensureNode(ctx, s.App.Version)
	case "python":
		return w.ensurePython(ctx)
	}
	return nil
}

// applyApp prepares an app site (its runtime is installed): folder, starter app, virtual
// environment, start script, environment file and service. A changed
// service is restarted; one the owner stopped stays stopped.
func (w *WebStack) applyApp(ctx context.Context, s agentproto.SiteSpec, uid, gid int) error {
	if err := w.prepareAppDir(ctx, s, uid, gid); err != nil {
		return err
	}
	files, err := w.appFiles(s)
	if err != nil {
		return err
	}
	// The folder can be passed through but not listed: each start script is
	// readable by its own site only, and the environment files (secrets)
	// by root only (systemd reads them before switching to the site's user).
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
	// Shells of the website (SSH, browser terminal) use the app's runtime.
	for _, f := range files {
		if f.restarts {
			continue
		}
		if err := atomicfile.Write(w.path(f.Path), f.Data, f.Mode); err != nil {
			return err
		}
	}
	// The guard covers the app's port before the app first listens on it.
	// Another site left out of it (its user is gone) does not stop this one;
	// the server repair reports it.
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
	if _, err := os.Stat(filepath.Join(dir, ".venv", "bin", "python")); err == nil {
		return nil
	}
	if out, err := runProc(ctx, Proc{Name: "python3", Args: []string{"-m", "venv", ".venv"}, UID: uid, GID: gid, Dir: dir,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + stack.HomeDir(s.Slug), "LANG=C.UTF-8"}}); err != nil {
		return cmdError("creating the Python virtual environment", out, err)
	}
	return nil
}

// writeAppUnit writes the files that need a restart when they change.
// Ownership and modes are set every time: an unchanged file is not
// rewritten.
func (w *WebStack) writeAppUnit(ctx context.Context, txn *fileTxn, slug string, gid int, files []desiredFile) (bool, error) {
	changed := false
	for _, f := range files {
		if !f.restarts {
			continue
		}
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

// startApp starts a new app (and after every reboot), keeps one the owner
// stopped stopped, restarts a changed one and makes sure any other runs.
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

// appFiles are the files an app's settings produce. Those that restart
// the app when they change are what systemd reads to run it.
func (w *WebStack) appFiles(s agentproto.SiteSpec) ([]desiredFile, error) {
	unit, err := stack.RenderAppUnit(s, w.host())
	if err != nil {
		return nil, err
	}
	return []desiredFile{
		{Path: stack.AppEnvFile(s.Slug), Data: stack.RenderAppEnv(*s.App), Mode: 0o600, restarts: true},
		{Path: stack.AppStartFile(s.Slug), Data: stack.RenderAppStart(s), Mode: 0o640, restarts: true},
		{Path: stack.AppUnitFile(s.Slug), Data: unit, Mode: 0o644, restarts: true},
		{Path: stack.AppProfileHook, Data: []byte(stack.AppProfileHookScript), Mode: 0o644},
		{Path: stack.AppShellFile(s.Slug), Data: stack.RenderAppShellEnv(s), Mode: 0o644},
	}, nil
}

// removeApp stops and removes an app's service and settings.
func (w *WebStack) removeApp(ctx context.Context, slug string) {
	unit := w.path(stack.AppUnitFile(slug))
	if _, err := os.Stat(unit); err != nil {
		return
	}
	_, _ = w.systemctl(ctx, "disable", "--now", stack.AppUnit(slug)+".service")
	_ = os.Remove(unit)
	_ = os.Remove(w.path(stack.AppEnvFile(slug)))
	_ = os.Remove(w.path(stack.AppStartFile(slug)))
	_ = os.Remove(w.path(stack.AppShellFile(slug)))
	_, _ = w.systemctl(ctx, "daemon-reload")
	// The port's rules go with the app; a rule left behind would be
	// harmless (ports are never reused), so a failure is not fatal here.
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
	case "", "python":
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

// AppControl starts, stops or restarts an app. Stopping also keeps it from
// starting at boot; starting turns that back on.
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

// AppStatus reports the app's service state.
func (w *WebStack) AppStatus(ctx context.Context, slug string) agentproto.AppStatus {
	st := agentproto.AppStatus{Active: "inactive"}
	if w.appExists(slug) != nil {
		return st
	}
	st.Exists = true
	// Only options every supported systemd has (Ubuntu 22.04 ships 249,
	// which lacks --timestamp=unix): the start time comes as microseconds
	// since boot and is turned into a date with the uptime.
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

// AppLog returns the app's latest output.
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

// AppDeps installs the app's dependencies as the site's user: npm for
// Node.js, pip into the virtual environment for
// Python.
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
	var name string
	var args []string
	switch p.Kind {
	case "node":
		if err := w.ensureNode(ctx, p.Version); err != nil {
			return agentproto.CommandOutput{}, err
		}
		if _, err := os.Stat(w.path(dir + "/package.json")); err != nil {
			return agentproto.CommandOutput{Output: "There is no package.json in the app folder, so there is nothing to install.\n"}, nil
		}
		env = append(env, "PATH="+stack.NodeDir(p.Version)+"/bin:/usr/local/bin:/usr/bin:/bin", "npm_config_cache="+home+"/tmp/.npm", "npm_config_update_notifier=false")
		// npm install follows package-lock.json and brings it up to date
		// when package.json changed (npm ci would refuse).
		name, args = stack.NodeDir(p.Version)+"/bin/npm", []string{"install", "--no-audit", "--no-fund"}
	default:
		if err := w.ensurePython(ctx); err != nil {
			return agentproto.CommandOutput{}, err
		}
		if _, err := os.Stat(w.path(dir + "/requirements.txt")); err != nil {
			return agentproto.CommandOutput{Output: "There is no requirements.txt in the app folder, so there is nothing to install.\n"}, nil
		}
		venv := stack.AppVenv(p.Slug)
		if _, err := os.Stat(w.path(venv + "/bin/pip")); err != nil {
			if out, err := runProc(ctx, Proc{Name: "python3", Args: []string{"-m", "venv", ".venv"}, UID: uid, GID: gid, Dir: w.path(dir),
				Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "LANG=C.UTF-8"}}); err != nil {
				return agentproto.CommandOutput{}, cmdError("creating the Python virtual environment", out, err)
			}
		}
		env = append(env, "PATH="+venv+"/bin:/usr/local/bin:/usr/bin:/bin", "VIRTUAL_ENV="+venv, "PIP_CACHE_DIR="+home+"/tmp/.pip-cache", "PIP_DISABLE_PIP_VERSION_CHECK=1")
		name, args = venv+"/bin/pip", []string{"install", "--no-input", "-r", "requirements.txt"}
	}
	var out bytes.Buffer
	stderr, err := runProc(ctx, Proc{Name: name, Args: args, UID: uid, GID: gid, Dir: w.path(dir), Env: env, Stdout: &out})
	log := "$ " + filepath.Base(name) + " " + strings.Join(args, " ") + "\n" + string(tailBytes(append(out.Bytes(), stderr...), 12000))
	if err != nil {
		// The output says why; return it rather than an error, which would
		// drop it.
		return agentproto.CommandOutput{Output: log + "\n" + err.Error() + "\n", Failed: true}, nil
	}
	return agentproto.CommandOutput{Output: log}, nil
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
