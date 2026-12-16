package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func fakeNode(t *testing.T, major string) []byte {
	t.Helper()
	if _, err := exec.LookPath("xz"); err != nil {
		t.Skip("needs tar and xz")
	}
	rel := stack.NodeReleases[major]
	src := filepath.Join(t.TempDir(), "node-v"+rel.Version+"-linux-x")
	mustWrite(t, filepath.Join(src, "bin", "node"), "#!/bin/sh\necho v"+rel.Version+"\n")
	out := filepath.Join(t.TempDir(), "node.tar.xz")
	if b, err := exec.Command("tar", "-cJf", out, "-C", filepath.Dir(src), filepath.Base(src)).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, b)
	}
	data, _ := os.ReadFile(out)
	sum := sha256.Sum256(data)
	old := rel.SHA256[runtime.GOARCH]
	rel.SHA256[runtime.GOARCH] = hex.EncodeToString(sum[:])
	t.Cleanup(func() { rel.SHA256[runtime.GOARCH] = old })
	return data
}

func TestNodeApp(t *testing.T) {
	w, sys := newTestStack(t)
	fake := w.Run
	w.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "tar" {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		}
		return fake(ctx, name, args...)
	}
	archive := fakeNode(t, "22")
	var urls []string
	w.Fetch = func(_ context.Context, url string) ([]byte, error) {
		urls = append(urls, url)
		return archive, nil
	}
	ctx := context.Background()
	spec := agentproto.SiteSpec{Slug: "api", Domain: "api.example.com", Kind: "node", WWW: "off",
		App: &agentproto.AppSpec{Version: "22", Command: "npm start", Port: 20003, MemoryMB: 512, Env: map[string]string{"SECRET": "s3cret"}}}
	if err := w.Apply(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if len(urls) != 1 || !strings.Contains(urls[0], "/v22.23.4/node-v22.23.4-linux-") {
		t.Fatalf("downloads %v", urls)
	}
	if p := problems(t, w, spec); len(p) != 0 {
		t.Fatalf("check right after the apply: %v", p)
	}
	if err := os.Chmod(w.path(stack.AppEnvFile("api")), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := problems(t, w, spec); p[stack.AppEnvFile("api")] != agentproto.ProblemPermissions {
		t.Fatalf("a readable env file is not reported: %v", p)
	}
	if err := os.Chmod(w.path(stack.AppEnvFile("api")), 0o600); err != nil {
		t.Fatal(err)
	}
	if !exists(w, stack.NodeDir("22")+"/bin/node") {
		t.Fatal("Node.js not unpacked")
	}
	for _, f := range []string{stack.AppDir("api") + "/server.js", stack.AppDir("api") + "/package.json", stack.AppUnitFile("api"), stack.AppStartFile("api")} {
		if !exists(w, f) {
			t.Errorf("missing %s", f)
		}
	}
	if fi, err := os.Stat(w.path(stack.AppEnvFile("api"))); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("env file: %v %v", fi, err)
	}
	if fi, err := os.Stat(w.path(stack.AppStartFile("api"))); err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("start script must be readable by the site's group only: %v %v", fi, err)
	}
	if fi, err := os.Stat(w.path(stack.AppConfDir)); err != nil || fi.Mode().Perm() != 0o711 {
		t.Fatalf("apps folder: %v %v", fi, err)
	}
	if !sys.ran("systemctl daemon-reload") || !sys.ran("systemctl enable --now skp-app-api.service") {
		t.Fatalf("not started: %v", sys.cmds)
	}
	vhost, _ := os.ReadFile(w.path(stack.VhostFile("api")))
	if !strings.Contains(string(vhost), "proxy_pass http://127.0.0.1:20003;") {
		t.Fatalf("vhost:\n%s", vhost)
	}

	sys.out["systemctl is-enabled"] = "enabled\n"
	spec.App.Env["SECRET"] = "new"
	sys.cmds = nil
	if err := w.Apply(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if len(urls) != 1 || !sys.ran("systemctl restart skp-app-api.service") {
		t.Fatalf("restart: %v %v", urls, sys.cmds)
	}
	sys.cmds = nil
	if err := w.Apply(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if sys.ran("systemctl restart") || !sys.ran("systemctl start skp-app-api.service") {
		t.Fatalf("unchanged apply: %v", sys.cmds)
	}
	sys.out["systemctl is-enabled"] = "disabled\n"
	spec.App.MemoryMB = 768
	sys.cmds = nil
	if err := w.Apply(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if sys.ran("systemctl restart skp-app") || sys.ran("systemctl start skp-app") || sys.ran("systemctl enable --now skp-app") {
		t.Fatalf("a stopped app was started: %v", sys.cmds)
	}

	sys.out["systemctl show skp-app-api.service"] = "ActiveState=active\nSubState=running\nUnitFileState=enabled\nMemoryCurrent=52428800\nNRestarts=2\nActiveEnterTimestampMonotonic=3500000000\n"
	w.Uptime = func() (time.Duration, error) { return 3600 * time.Second, nil }
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	w.Now = func() time.Time { return now }
	sys.cmds = nil
	st := w.AppStatus(ctx, "api")
	if st.Active != "active" || !st.Enabled || st.Restarts != 2 || st.MemoryBytes != 52428800 || !st.Since.Equal(now.Add(-100*time.Second)) {
		t.Fatalf("status: %+v", st)
	}
	for _, c := range sys.cmds {
		if strings.Contains(c, "--timestamp") {
			t.Fatalf("an option Ubuntu 22.04's systemd lacks: %s", c)
		}
	}

	if err := w.AppControl(ctx, "api", "stop"); err != nil || !sys.ran("systemctl disable --now skp-app-api.service") {
		t.Fatalf("stop: %v %v", err, sys.cmds)
	}
	if err := w.AppControl(ctx, "nope", "start"); err == nil {
		t.Fatal("controlled a site without an app")
	}
	if err := w.Delete(ctx, "api"); err != nil {
		t.Fatal(err)
	}
	if exists(w, stack.AppUnitFile("api")) || exists(w, stack.AppEnvFile("api")) {
		t.Fatal("app service left behind")
	}
}

func TestNodeChecksum(t *testing.T) {
	w, _ := newTestStack(t)
	_ = fakeNode(t, "20")
	w.Fetch = func(context.Context, string) ([]byte, error) { return []byte("not node"), nil }
	err := w.ensureNode(context.Background(), "20")
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered download: %v", err)
	}
	if exists(w, stack.NodeDir("20")) {
		t.Fatal("tampered Node.js installed")
	}
}

func TestAppParams(t *testing.T) {
	for _, p := range []appParams{{Slug: "a", Action: "kill"}, {Slug: "../x"}, {Slug: "a", Kind: "node", Version: "16"}, {Slug: "a", Lines: 5000}, {Slug: "a", Kind: "ruby"}} {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
	if (appParams{Slug: "a", Kind: "node", Version: "24", Action: "restart"}).Validate() != nil {
		t.Error("good params refused")
	}
}

// Installing a Node.js app's packages also builds it (Next.js, Nuxt, NestJS need a build before they
// start); an app without a build script is left as it is, which npm's --if-present decides.
func TestAppDepsBuildsNodeApps(t *testing.T) {
	w, sys := newTestStack(t)
	sys.users["s_api"] = true
	mustWrite(t, w.path(stack.NodeDir("22")+"/bin/node"), "")
	mustWrite(t, w.path(stack.AppDir("api")+"/package.json"), `{"scripts":{"build":"next build"}}`)
	mustWrite(t, w.path(stack.AppEnvFile("api")), string(stack.RenderAppEnv(agentproto.AppSpec{Env: map[string]string{"NEXT_PUBLIC_API": `https://api.example.com/"v1"`}})))
	var ran []string
	fail := map[string]string{}
	w.Proc = func(_ context.Context, p Proc) ([]byte, error) {
		line := filepath.Base(p.Name) + " " + strings.Join(p.Args, " ")
		ran = append(ran, line)
		if !slices.Contains(p.Env, "PATH="+stack.NodeDir("22")+"/bin:/usr/local/bin:/usr/bin:/bin") || p.Dir != w.path(stack.AppDir("api")) {
			t.Errorf("%s runs with %v in %s", line, p.Env, p.Dir)
		}
		if build := strings.Contains(line, " build"); slices.Contains(p.Env, `NEXT_PUBLIC_API=https://api.example.com/"v1"`) != build {
			t.Errorf("%s: the app's variables are only for the build, got %v", line, p.Env)
		}
		if msg, ok := fail[line]; ok {
			return []byte(msg), errors.New("exit status 1")
		}
		return []byte("did " + line + "\n"), nil
	}
	ctx := context.Background()
	params := agentproto.AppParams{Slug: "api", Kind: "node", Version: "22"}

	out, err := w.AppDeps(ctx, params)
	want := []string{"npm install --no-audit --no-fund", "npm run build --if-present"}
	if err != nil || out.Failed || !slices.Equal(ran, want) {
		t.Fatalf("ran %v: %+v %v", ran, out, err)
	}
	if !strings.Contains(out.Output, "$ npm run build --if-present") || !strings.Contains(out.Output, "did npm run build") {
		t.Fatalf("the build is not in the output:\n%s", out.Output)
	}

	ran, fail["npm run build --if-present"] = nil, "Type error: x is not assignable"
	out, err = w.AppDeps(ctx, params)
	if err != nil || !out.Failed || !strings.Contains(out.Output, "Type error") {
		t.Fatalf("a failed build: %+v %v", out, err)
	}

	ran, fail["npm install --no-audit --no-fund"] = nil, "ETARGET"
	out, _ = w.AppDeps(ctx, params)
	if !out.Failed || !slices.Equal(ran, want[:1]) {
		t.Fatalf("built after a failed install: ran %v, %+v", ran, out)
	}
}
