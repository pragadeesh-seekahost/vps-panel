package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agent"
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

	allowed := []uint32{0}
	gid := -1
	if f.dev {
		// Development: the API runs as the same user as the agent.
		allowed = append(allowed, uint32(os.Getuid()))
		log.Warn("development mode: agent accepts the current user", "uid", os.Getuid())
	} else {
		if os.Geteuid() != 0 {
			return errors.New("the agent must run as root (use --dev for local development)")
		}
		u, err := user.Lookup(cfg.PanelUser)
		if err != nil {
			return fmt.Errorf("panel user %q: %w", cfg.PanelUser, err)
		}
		uid, err := strconv.ParseUint(u.Uid, 10, 32)
		if err != nil {
			return err
		}
		if gid, err = strconv.Atoi(u.Gid); err != nil {
			return err
		}
		allowed = append(allowed, uint32(uid))
	}

	ln, err := agent.Listen(cfg.AgentSocket, gid)
	if err != nil {
		return fmt.Errorf("agent socket: %w", err)
	}
	srv := agent.NewServer(log, allowed...)
	self, err := os.Executable()
	if err != nil {
		return err
	}
	panelPort := 8443
	if _, port, err := net.SplitHostPort(cfg.Listen); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			panelPort = n
		}
	}
	// The distribution decides package names, paths and service names. On
	// a system without a profile the agent still runs, so the owner can sign
	// in, read logs and update the panel, but changes nothing it does not
	// know how to change.
	profile, osErr := platform.Detect("/")
	if osErr != nil {
		log.Error("this system is not supported; only sign-in, logs, files, the root terminal and panel updates work", "err", osErr)
	} else {
		log.Info("system", "profile", profile.Key, "os", profile.OS.String())
	}
	sec := &agent.SecurityOps{Log: log, PanelPort: panelPort, StateDir: cfg.DataDir, AuthLog: filepath.Join(cfg.LogDir, "auth.log"), LogDir: cfg.LogDir}
	agent.RegisterDefaultOps(srv, agent.Deps{
		OS:           profile,
		OSError:      osErr,
		Services:     agent.Systemctl{},
		Stack:        &agent.WebStack{},
		Security:     sec,
		RootPassword: &agent.RootPassword{},
		PanelUser:    cfg.PanelUser,
		Support:      &agent.SupportOps{Cfg: cfg, ConfigPath: f.config},
		Update: &agent.UpdateOps{
			PolicyFile: cfg.Update.PolicyFile, StateDir: cfg.Update.StateDir,
			Self: self, ConfigPath: f.config,
		},
	})
	if profile != nil {
		// The panel's logs rotate from the first start, before any grows.
		if _, err := sec.RepairPanelLogrotate(); err != nil {
			log.Warn("panel log rotation", "err", err)
		}
	}

	ctx, stop := signalContext()
	defer stop()
	if profile != nil {
		// The app port guard is loaded again (a rule set flushed by hand,
		// or a server updated from before the guard existed). In the
		// background: it may install nftables first.
		go func() {
			if err := sec.Stack.SyncAppGuard(ctx); err != nil {
				log.Warn("app port guard", "err", err)
			}
		}()
		// New and changed website files are checked as they arrive.
		go func() {
			if err := (&agent.Watcher{Sec: sec, Log: log}).Run(ctx); err != nil {
				log.Warn("file watcher stopped", "err", err)
			}
		}()
	}
	log.Info("agent listening", "socket", cfg.AgentSocket, "version", version.Version)
	return srv.Serve(ctx, ln)
}
