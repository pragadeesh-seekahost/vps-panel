package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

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
