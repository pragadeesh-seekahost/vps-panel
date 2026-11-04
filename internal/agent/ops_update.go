package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/updater"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

// UpdateOps lets the panel see and steer the updater. Installing runs in its
// own systemd unit (skpanel-update-now.service) because it restarts the
// agent and the panel.
type UpdateOps struct {
	PolicyFile string
	StateDir   string
	Self       string // path of this binary, for `skpanel update check`
	ConfigPath string
	// Run executes a command; tests replace it.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func (u *UpdateOps) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if u.Run != nil {
		return u.Run(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func (u *UpdateOps) info() (agentproto.UpdateInfo, error) {
	st, err := updater.ReadStatus(filepath.Join(u.StateDir, "status.json"))
	if err != nil {
		return agentproto.UpdateInfo{}, err
	}
	pol, err := updater.LoadPolicy(u.PolicyFile)
	if err != nil {
		return agentproto.UpdateInfo{}, err
	}
	sb, _ := json.Marshal(st)
	pb, _ := json.Marshal(pol)
	return agentproto.UpdateInfo{Version: version.Version, Status: sb, Policy: pb}, nil
}

type updatePolicyParams agentproto.UpdatePolicy

func (p updatePolicyParams) Validate() error {
	return updater.Policy{Auto: p.Auto, Channel: p.Channel, Window: p.Window, Pin: p.Pin}.Validate()
}

func registerUpdateOps(s *Server, u *UpdateOps) {
	s.Register(Op{
		Name: agentproto.OpUpdateStatus,
		Handle: Typed(func(context.Context, NoParams) (agentproto.UpdateInfo, error) {
			return u.info()
		}),
	})
	s.Register(Op{
		Name:    agentproto.OpUpdateCheck,
		Timeout: 2 * time.Minute,
		Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.UpdateInfo, error) {
			if out, err := u.run(ctx, u.Self, "update", "check", "--config", u.ConfigPath); err != nil {
				return agentproto.UpdateInfo{}, &agentproto.Error{Code: agentproto.CodeInternal, Message: "update check failed: " + lastLine(out)}
			}
			return u.info()
		}),
	})
	s.Register(Op{
		Name: agentproto.OpUpdateApply,
		Handle: Typed(func(ctx context.Context, _ NoParams) (agentproto.UpdateInfo, error) {
			if out, err := u.run(ctx, "systemctl", "start", "--no-block", "skpanel-update-now.service"); err != nil {
				return agentproto.UpdateInfo{}, fmt.Errorf("start update: %w: %s", err, out)
			}
			return u.info()
		}),
	})
	s.Register(Op{
		Name: agentproto.OpUpdateSetPolicy,
		Handle: Typed(func(_ context.Context, p updatePolicyParams) (agentproto.UpdateInfo, error) {
			if err := updater.SavePolicy(u.PolicyFile, updater.Policy{Auto: p.Auto, Channel: p.Channel, Window: p.Window, Pin: p.Pin}); err != nil {
				return agentproto.UpdateInfo{}, err
			}
			return u.info()
		}),
	})
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	l := strings.TrimPrefix(lines[len(lines)-1], "skpanel: ")
	if len(l) > 300 {
		l = l[:300]
	}
	return l
}
