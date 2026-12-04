package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agent"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/platform"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
)

func runAgent(args []string) error {
	f := newFlags("agent")
	cfg, err := f.load(args)
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel).With("component", "agent")
	allowed, gid, err := agentPeers(cfg.PanelUser, f.dev, log)
	if err != nil {
		return err
	}
	ln, err := agent.Listen(cfg.AgentSocket, gid)
	if err != nil {
		return fmt.Errorf("agent socket: %w", err)
	}
	srv := agent.NewServer(log, allowed...)
	sec, supported, err := registerAgentOps(srv, cfg, f.config, log)
	if err != nil {
		return err
	}
	ctx, stop := signalContext()
	defer stop()
	if supported {
		startAgentWatchers(ctx, sec, log)
	}
	log.Info("agent listening", "socket", cfg.AgentSocket, "version", version.Version)
	return srv.Serve(ctx, ln)
}

// agentPeers are the user ids allowed on the agent socket and the group
// that owns it (-1: unchanged). In development the API runs as the same
// user as the agent.
func agentPeers(panelUser string, dev bool, log *slog.Logger) ([]uint32, int, error) {
	if dev {
		log.Warn("development mode: agent accepts the current user", "uid", os.Getuid())
		return []uint32{0, uint32(os.Getuid())}, -1, nil
	}
	if os.Geteuid() != 0 {
		return nil, 0, errors.New("the agent must run as root (use --dev for local development)")
	}
	u, err := user.Lookup(panelUser)
	if err != nil {
		return nil, 0, fmt.Errorf("panel user %q: %w", panelUser, err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, 0, err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return nil, 0, err
	}
	return []uint32{0, uint32(uid)}, gid, nil
}

// registerAgentOps registers every operation. The distribution decides
// package names, paths and service names. On a system without a profile
// the agent still runs, so the owner can sign in, read logs and update the
// panel, but changes nothing it does not know how to change.
func registerAgentOps(srv *agent.Server, cfg config.Config, configPath string, log *slog.Logger) (*agent.SecurityOps, bool, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, false, err
	}
	profile, osErr := platform.Detect("/")
	if osErr != nil {
		log.Error("this system is not supported; only sign-in, logs, files, the root terminal and panel updates work", "err", osErr)
	} else {
		log.Info("system", "profile", profile.Key, "os", profile.OS.String())
	}
	sec := &agent.SecurityOps{Log: log, PanelPort: panelPort(cfg.Listen), StateDir: cfg.DataDir, AuthLog: filepath.Join(cfg.LogDir, "auth.log"), LogDir: cfg.LogDir}
	agent.RegisterDefaultOps(srv, agent.Deps{
		OS:           profile,
		OSError:      osErr,
		Services:     agent.Systemctl{},
		Stack:        &agent.WebStack{},
		Security:     sec,
		RootPassword: &agent.RootPassword{},
		PanelUser:    cfg.PanelUser,
		Support:      &agent.SupportOps{Cfg: cfg, ConfigPath: configPath},
		Update:       &agent.UpdateOps{PolicyFile: cfg.Update.PolicyFile, StateDir: cfg.Update.StateDir, Self: self, ConfigPath: configPath},
	})
	if profile == nil {
		return sec, false, nil
	}
	// The panel's logs rotate from the first start, before any grows.
	if _, err := sec.RepairPanelLogrotate(); err != nil {
		log.Warn("panel log rotation", "err", err)
	}
	return sec, true, nil
}

// startAgentWatchers loads the app port guard again (a rule set flushed by
// hand, or a server updated from before the guard existed; it may install
// nftables first) and checks new and changed website files as they
// arrive.
func startAgentWatchers(ctx context.Context, sec *agent.SecurityOps, log *slog.Logger) {
	go func() {
		if err := sec.Stack.SyncAppGuard(ctx); err != nil {
			log.Warn("app port guard", "err", err)
		}
	}()
	go func() {
		if err := (&agent.Watcher{Sec: sec, Log: log}).Run(ctx); err != nil {
			log.Warn("file watcher stopped", "err", err)
		}
	}()
}
