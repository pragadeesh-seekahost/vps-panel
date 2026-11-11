package agent

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

// WP-CLI is pinned to one release and verified against its published
// SHA-512 before it is ever run.
const (
	WPCLIVersion = "2.12.0"
	WPCLISHA512  = "be928f6b8ca1e8dfb9d2f4b75a13aa4aee0896f8a9a0a1c45cd5d2c98605e6172e6d014dda2e27f88c98befc16c040cbb2bd1bfa121510ea5cdf5f6a30fe8832"
	wpcliURL     = "https://github.com/wp-cli/wp-cli/releases/download/v" + WPCLIVersion + "/wp-cli-" + WPCLIVersion + ".phar"
	wpcliDir     = "/usr/local/lib/skpanel"
	wpcliMaxSize = 20 << 20
	wpOutputCap  = 512 << 10
)

func wpcliPath() string { return wpcliDir + "/wp-cli-" + WPCLIVersion + ".phar" }

// WP-CLI commands the panel may run. Everything runs as the site user,
// who could run PHP anyway; the list keeps the agent's surface small.
var wpCommands = map[string][]string{
	"core":             {"download", "install", "version", "check-update", "update", "update-db", "verify-checksums", "is-installed"},
	"config":           {"create", "set", "get", "has"},
	"plugin":           {"list", "update", "activate", "deactivate", "delete", "install", "verify-checksums", "auto-updates", "is-installed"},
	"theme":            {"list", "update", "activate", "delete", "install", "is-installed"},
	"user":             {"list", "get", "update", "create"},
	"option":           {"get", "update", "delete"},
	"maintenance-mode": {"activate", "deactivate", "is-active", "status"},
	"cache":            {"flush"},
	"rewrite":          {"flush", "structure"},
	"search-replace":   nil, // any arguments (validated below)
	"language":         {"core"},
}

// Global flags that would change what WP-CLI runs or where.
var wpForbiddenFlags = []string{"--require", "--exec", "--path", "--ssh", "--http", "--url", "--context", "--allow-root", "--skip-packages=false"}

type wpRunParams agentproto.WPRunParams

func (p wpRunParams) Validate() error {
	if err := stack.ValidSlug(p.Slug); err != nil {
		return err
	}
	if err := stack.ValidPHP(p.PHP); err != nil {
		return err
	}
	if len(p.Args) == 0 || len(p.Args) > 64 {
		return errors.New("invalid WP-CLI command")
	}
	subs, ok := wpCommands[p.Args[0]]
	if !ok {
		return fmt.Errorf("WP-CLI command %q is not allowed", p.Args[0])
	}
	if subs != nil && (len(p.Args) < 2 || !slices.Contains(subs, p.Args[1])) {
		return fmt.Errorf("WP-CLI command %q is not allowed", strings.Join(p.Args[:min(2, len(p.Args))], " "))
	}
	coreInstall := len(p.Args) > 1 && p.Args[0] == "core" && p.Args[1] == "install"
	for _, a := range p.Args {
		if len(a) > 4096 || strings.ContainsRune(a, 0) {
			return errors.New("invalid WP-CLI argument")
		}
		for _, f := range wpForbiddenFlags {
			if f == "--url" && coreInstall {
				continue // core install needs the site's address
			}
			if a == f || strings.HasPrefix(a, f+"=") {
				return fmt.Errorf("WP-CLI flag %s is not allowed", f)
			}
		}
	}
	if len(p.Stdin) > 64<<10 {
		return errors.New("input too large")
	}
	if p.Timeout < 0 || p.Timeout > 1800 {
		return errors.New("invalid timeout")
	}
	return nil
}

// WPOps runs WP-CLI for sites.
type WPOps struct {
	Stack *WebStack
	// Fetch downloads a URL (tests replace it).
	Fetch func(ctx context.Context, url string) ([]byte, error)

	mu sync.Mutex
}

func (o *WPOps) fetch(ctx context.Context, url string) ([]byte, error) {
	if o.Fetch != nil {
		return o.Fetch(ctx, url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "skpanel")
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, wpcliMaxSize))
}

// ensureWPCLI installs the pinned WP-CLI if it is missing or altered.
func (o *WPOps) ensureWPCLI(ctx context.Context) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	path := o.Stack.path(wpcliPath())
	if b, err := os.ReadFile(path); err == nil && checksum(b) == WPCLISHA512 {
		return path, nil
	}
	body, err := o.fetch(ctx, wpcliURL)
	if err != nil {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading WP-CLI failed: " + err.Error()}
	}
	if checksum(body) != WPCLISHA512 {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded WP-CLI did not match its published checksum, so it was not used"}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := writeAtomic(path, body, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func checksum(b []byte) string {
	sum := sha512.Sum512(b)
	return hex.EncodeToString(sum[:])
}

// Run executes WP-CLI as the site user from the site's public folder.
func (o *WPOps) Run(ctx context.Context, p agentproto.WPRunParams) (agentproto.WPRunResult, error) {
	uid, gid, err := o.Stack.siteUser(p.Slug)
	if err != nil {
		return agentproto.WPRunResult{}, err
	}
	php := o.Stack.OS.PHP.CLI(p.PHP)
	if _, err := os.Stat(o.Stack.path(php)); err != nil {
		return agentproto.WPRunResult{}, &agentproto.Error{Code: agentproto.CodeInvalidParams, Message: fmt.Sprintf("the PHP %s command line is not installed", p.PHP)}
	}
	phar, err := o.ensureWPCLI(ctx)
	if err != nil {
		return agentproto.WPRunResult{}, err
	}
	timeout := 300 * time.Second
	if p.Timeout > 0 {
		timeout = time.Duration(p.Timeout) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	home := stack.HomeDir(p.Slug)
	args := append([]string{"-d", "memory_limit=512M", phar, "--path=" + stack.DocRoot(p.Slug), "--no-color"}, p.Args...)
	cmd := exec.CommandContext(ctx, php, args...)
	cmd.Dir = stack.DocRoot(p.Slug)
	cmd.Env = []string{
		"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8",
		"HOME=" + home + "/tmp", // the home itself is root-owned
		"WP_CLI_CACHE_DIR=" + home + "/tmp/.wp-cli-cache",
		"WP_CLI_PACKAGES_DIR=" + home + "/tmp/.wp-cli-packages",
		"WP_CLI_CONFIG_PATH=/dev/null",
		"WP_CLI_DISABLE_AUTO_CHECK_UPDATE=1",
	}
	cmd.Stdin = strings.NewReader(p.Stdin)
	stdout := &cappedBuffer{limit: wpOutputCap}
	stderr := &cappedBuffer{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}},
		Setpgid:    true,
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	res := agentproto.WPRunResult{Output: stdout.String(), Errors: strings.TrimSpace(stderr.String())}
	var ee *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return res, &agentproto.Error{Code: agentproto.CodeTimeout, Message: "WP-CLI did not finish in time"}
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
	case err != nil:
		return res, err
	}
	return res, nil
}

func registerWPOps(s *Server, o *WPOps) {
	s.Register(Op{Name: agentproto.OpWPRun, Timeout: 31 * time.Minute, Handle: Typed(func(ctx context.Context, p wpRunParams) (agentproto.WPRunResult, error) {
		return o.Run(ctx, agentproto.WPRunParams(p))
	})})
}
