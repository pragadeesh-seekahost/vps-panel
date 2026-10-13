// Command skpanel is the VPS control panel. One binary provides every
// component, selected by subcommand:
//
//	skpanel serve    HTTPS API + web UI (runs as the unprivileged panel user)
//	skpanel agent    privileged agent on a Unix socket (runs as root)
//	skpanel version  print build information
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agent"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/api"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/tlsutil"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
	"github.com/pragadeesh-seekahost/vps-panel/web"
)

const usage = `usage: skpanel <command> [flags]

commands:
  serve     run the HTTPS API and web UI
  agent     run the privileged agent (root)
  version   print version information
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "serve":
		err = runServe(args)
	case "agent":
		err = runAgent(args)
	case "version", "--version", "-v":
		fmt.Printf("skpanel %s (commit %s, built %s)\n", version.Version, version.Commit, version.Date)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "skpanel: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "skpanel: %v\n", err)
		os.Exit(1)
	}
}

// loadConfig parses the common flags of a subcommand and loads the config.
func loadConfig(name string, args []string) (cfg config.Config, dev bool, err error) {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	path := fl.String("config", config.DefaultPath, "path to config.toml")
	fl.BoolVar(&dev, "dev", false, "development mode: allow running without root/panel user")
	if err := fl.Parse(args); err != nil {
		return cfg, false, err
	}
	cfg, err = config.Load(*path)
	return cfg, dev, err
}

func newLogger(level string) *slog.Logger {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(level))
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: lv}))
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

func runServe(args []string) error {
	cfg, _, err := loadConfig("serve", args)
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	if os.Geteuid() == 0 {
		return errors.New("refusing to serve as root; run as the panel user (" + cfg.PanelUser + ")")
	}
	if err := cfg.EnsureDirs(); err != nil {
		return err
	}
	certPath, keyPath, err := tlsutil.EnsureSelfSigned(cfg.TLSDir, tlsutil.LocalHosts(), time.Now())
	if err != nil {
		return fmt.Errorf("tls: %w", err)
	}
	if fp, err := tlsutil.Fingerprint(certPath); err == nil {
		log.Info("panel certificate", "sha256", fp)
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           api.New(log, agentclient.New(cfg.AgentSocket), web.Dist()).Handler(),
		TLSConfig:         tlsutil.ServerConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	ctx, stop := signalContext()
	defer stop()
	errc := make(chan error, 1)
	go func() {
		log.Info("panel listening", "addr", cfg.Listen, "version", version.Version)
		errc <- srv.ListenAndServeTLS(certPath, keyPath)
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func runAgent(args []string) error {
	cfg, dev, err := loadConfig("agent", args)
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel).With("component", "agent")

	allowed := []uint32{0}
	gid := -1
	if dev {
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
	agent.RegisterDefaultOps(srv, agent.Systemctl{})

	ctx, stop := signalContext()
	defer stop()
	log.Info("agent listening", "socket", cfg.AgentSocket, "version", version.Version)
	return srv.Serve(ctx, ln)
}
