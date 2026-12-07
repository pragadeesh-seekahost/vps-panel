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
	if _, err := sec.RepairPanelLogrotate(); err != nil {
		log.Warn("panel log rotation", "err", err)
	}
	return sec, true, nil
}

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
