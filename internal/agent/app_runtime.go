package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

var (
	nodeMu   sync.Mutex
	pythonMu sync.Mutex
)

func (w *WebStack) ensureNode(ctx context.Context, major string) error {
	rel, ok := stack.NodeReleases[major]
	if !ok {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "unknown Node.js version " + major}
	}
	nodeMu.Lock()
	defer nodeMu.Unlock()
	name := fmt.Sprintf("node-v%s-linux-%s.tar.xz", rel.Version, stack.NodeArch(runtime.GOARCH))
	return w.installRuntime(ctx, runtimeArchive{
		what: "Node.js " + major, dir: stack.NodeDir(major), bin: "bin/node", space: spaceNode,
		name: name, url: "https://nodejs.org/dist/v" + rel.Version + "/" + name, sha256: rel.SHA256[runtime.GOARCH], unpack: "-xJf",
	})
}

// ensurePythonBuild installs a pinned Python for apps that chose a version; see stack.PythonRelease.
func (w *WebStack) ensurePythonBuild(ctx context.Context, minor string) error {
	rel, ok := stack.PythonReleases[minor]
	if !ok {
		return &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: "unknown Python version " + minor}
	}
	pythonMu.Lock()
	defer pythonMu.Unlock()
	name, url := stack.PythonArchive(minor, runtime.GOARCH)
	return w.installRuntime(ctx, runtimeArchive{
		what: "Python " + minor, dir: stack.PythonDir(minor), bin: "bin/python3", space: spacePython,
		name: name, url: url, sha256: rel.SHA256[runtime.GOARCH], unpack: "-xzf",
	})
}

type runtimeArchive struct {
	what, dir, bin string
	name, url      string
	sha256, unpack string
	space          uint64
}

// installRuntime downloads a pinned archive, checks it against its published checksum and unpacks
// it into its own folder, switched in whole so a cut-off install is never used.
func (w *WebStack) installRuntime(ctx context.Context, a runtimeArchive) error {
	dir := w.path(a.dir)
	if _, err := os.Stat(filepath.Join(dir, a.bin)); err == nil {
		return nil
	}
	if a.sha256 == "" {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: a.what + " is not available for " + runtime.GOARCH}
	}
	if err := w.requireFree(a.dir, a.space, "install "+a.what); err != nil {
		return err
	}
	body, err := w.fetch(ctx, a.url, 200<<20)
	if err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading " + a.what + " failed: " + err.Error()}
	}
	got := sha256.Sum256(body)
	if hex.EncodeToString(got[:]) != a.sha256 {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded " + a.what + " did not match its published checksum, so it was not used"}
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".runtime-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, a.name)
	if err := os.WriteFile(archive, body, 0o600); err != nil {
		return err
	}
	out := filepath.Join(tmp, "unpacked")
	if err := os.Mkdir(out, 0o755); err != nil {
		return err
	}
	if o, err := w.run(ctx, "tar", a.unpack, archive, "-C", out, "--strip-components=1", "--no-same-owner"); err != nil {
		return cmdError("unpacking "+a.what, o, err)
	}
	if _, err := os.Stat(filepath.Join(out, a.bin)); err != nil {
		return &agentproto.Error{Code: agentproto.CodeInternal, Message: "the " + a.what + " archive has no " + a.bin}
	}
	return os.Rename(out, dir)
}

func (w *WebStack) ensurePython(ctx context.Context) error {
	pythonMu.Lock()
	defer pythonMu.Unlock()
	return w.ensurePackages(ctx, platform.CompPythonApps, spacePython, "install Python for apps")
}

// ensurePackages installs a component's packages when any of them is missing.
func (w *WebStack) ensurePackages(ctx context.Context, c platform.Component, space uint64, what string) error {
	want := w.OS.Packages(c)
	pk := w.packages(ctx, want...)
	if !slices.ContainsFunc(want, func(name string) bool { return !pk[name].Installed }) {
		return nil
	}
	if err := w.requireFree("/", space, what); err != nil {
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
		return w.ensureAppPython(ctx, s.App.Version)
	}
	return nil
}

func (w *WebStack) ensureAppPython(ctx context.Context, version string) error {
	if version == stack.ServerPython {
		return w.ensurePython(ctx)
	}
	return w.ensurePythonBuild(ctx, version)
}

// venvHome returns the folder of the Python a virtual environment was made with, from its
// pyvenv.cfg. The file is the site user's, so it is read without following links, and only if it
// is a small regular file.
func venvHome(venv string) (string, bool) {
	fd, err := syscall.Open(filepath.Join(venv, "pyvenv.cfg"), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return "", false
	}
	f := os.NewFile(uintptr(fd), "pyvenv.cfg")
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return "", false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == "home" {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}
