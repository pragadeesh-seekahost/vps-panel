package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/api"
	"github.com/pragadeesh-seekahost/vps-panel/internal/audit"
	"github.com/pragadeesh-seekahost/vps-panel/internal/auth"
	"github.com/pragadeesh-seekahost/vps-panel/internal/backup"
	"github.com/pragadeesh-seekahost/vps-panel/internal/config"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/security"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stats"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
	"github.com/pragadeesh-seekahost/vps-panel/internal/tlsutil"
	diskusage "github.com/pragadeesh-seekahost/vps-panel/internal/usage"
	"github.com/pragadeesh-seekahost/vps-panel/internal/version"
	"github.com/pragadeesh-seekahost/vps-panel/web"
)

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

// panel is the opened state shared by `serve` and the admin commands.
type panel struct {
	box   *secretbox.Box
	db    *store.DB
	audit *audit.Log
	auth  *auth.Service
}

// keepHistory is how long finished jobs, alerts, backup runs, scans and the
// activity log are kept.
const keepHistory = 365 * 24 * time.Hour

// housekeep removes expired sessions and old history every 10 minutes.
func (p *panel) housekeep(ctx context.Context, log *slog.Logger) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cutoff := time.Now().Add(-keepHistory)
		if err := p.auth.Cleanup(ctx); err != nil {
			log.Warn("session cleanup", "err", err)
		}
		if err := p.db.PruneHistory(ctx, cutoff); err != nil {
			log.Warn("history cleanup", "err", err)
		}
		if _, err := p.audit.Prune(ctx, cutoff); err != nil {
			log.Warn("activity log cleanup", "err", err)
		}
	}
}

// agentRootPassword checks root's password through the agent.
type agentRootPassword struct{ c *agentclient.Client }

func (a agentRootPassword) Available(ctx context.Context) (bool, error) {
	var st agentproto.RootPasswordStatus
	err := a.c.Call(ctx, agentproto.OpRootPasswordStatus, nil, &st)
	return st.Available, err
}

func (a agentRootPassword) Verify(ctx context.Context, password string) (bool, error) {
	var res agentproto.RootPasswordVerifyResult
	err := a.c.Call(ctx, agentproto.OpRootPasswordVerify, agentproto.RootPasswordVerifyParams{Password: password}, &res)
	return res.Valid, err
}

func openPanel(ctx context.Context, cfg config.Config, log *slog.Logger) (*panel, error) {
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "state.db"))
	if err != nil {
		return nil, err
	}
	box, err := secretbox.LoadOrCreate(filepath.Join(cfg.DataDir, "secret.key"))
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("secret key: %w", err)
	}
	al := audit.New(db, log, filepath.Join(cfg.LogDir, "audit.log"))
	var rootPW auth.RootPasswordChecker
	if cfg.ClaimWithRootPassword {
		rootPW = agentRootPassword{agentclient.New(cfg.AgentSocket)}
	}
	svc := auth.NewService(auth.Config{
		RootPassword: rootPW,
		DB:           db, Box: box, Audit: al, Log: log,
		AuthLog:        auth.NewAuthLog(filepath.Join(cfg.LogDir, "auth.log")),
		ClaimTokenFile: filepath.Join(cfg.DataDir, "claim-token"),
	})
	return &panel{db: db, box: box, audit: al, auth: svc}, nil
}

// acmeHTTPClient trusts the system roots plus, for test CAs, caFile.
func acmeHTTPClient(caFile string) (*http.Client, error) {
	if caFile == "" {
		return &http.Client{Timeout: 60 * time.Second}, nil
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	pemData, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("acme ca_file: %w", err)
	}
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("acme ca_file %s: no certificates", caFile)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return &http.Client{Timeout: 60 * time.Second, Transport: tr}, nil
}

func runServe(args []string) error {
	cfg, err := newFlags("serve").load(args)
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	if os.Geteuid() == 0 {
		return errors.New("refusing to serve as root; run as the panel user (" + cfg.PanelUser + ")")
	}
	ctx, stop := signalContext()
	defer stop()

	p, err := openPanel(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer p.db.Close()
	if err := p.auth.EnsureClaimToken(ctx); err != nil {
		return fmt.Errorf("claim code: %w", err)
	}
	if claimed, _ := p.auth.IsClaimed(ctx); !claimed {
		log.Info("server is not claimed yet; run `sudo skpanel claim-token` to see the claim code")
	}

	certPath, keyPath, err := tlsutil.EnsureSelfSigned(cfg.TLSDir, tlsutil.LocalHosts(), time.Now())
	if err != nil {
		return fmt.Errorf("tls: %w", err)
	}
	if fp, err := tlsutil.Fingerprint(certPath); err == nil {
		log.Info("panel certificate", "sha256", fp)
	}

	go p.housekeep(ctx, log)

	mstore, err := metrics.OpenStore(ctx, filepath.Join(cfg.DataDir, "metrics.db"))
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	defer mstore.Close()
	msvc := metrics.NewService(mstore, metrics.NewCollector("/"), log.With("component", "metrics"))
	go msvc.Run(ctx)

	agentc := agentclient.New(cfg.AgentSocket)
	host, _ := os.Hostname()
	engine := alerts.NewEngine(alerts.Config{
		DB: p.db, Box: p.box, Log: log.With("component", "alerts"), Server: host,
		Latest: msvc.Latest,
		Services: func(ctx context.Context) ([]agentproto.ServiceStatus, error) {
			var res agentproto.ServiceListResult
			err := agentc.Call(ctx, agentproto.OpServiceList, nil, &res)
			return res.Services, err
		},
	})
	go engine.Run(ctx)

	runner := jobs.NewRunner(p.db, log.With("component", "jobs"))
	// Start-up clean-ups write to the database. When they fail (a full
	// disk), the panel still starts: the owner needs it most then, to see
	// why and free space. The next start cleans up.
	cut, err := runner.Recover(ctx)
	if err != nil {
		log.Error("marking interrupted jobs", "err", err)
	}
	acmeHTTP, err := acmeHTTPClient(cfg.ACME.CAFile)
	if err != nil {
		return err
	}
	sitesSvc := sites.New(sites.Config{
		DB: p.db, Agent: agentc, Jobs: runner, Log: log.With("component", "sites"), Box: p.box,
		ACME: sites.NewACME(sites.ACMEConfig{
			DirectoryURL: cfg.ACME.DirectoryURL, AccountKeyFile: filepath.Join(cfg.DataDir, "acme-account.key"),
			HTTPClient: acmeHTTP, SkipPreflight: cfg.ACME.SkipPreflight,
		}),
	})
	if err := sitesSvc.Recover(ctx); err != nil {
		log.Error("marking interrupted site changes", "err", err)
	}
	go sitesSvc.RunRenewals(ctx)
	// Sites whose change the restart cut off are repaired once the agent
	// answers (it may be starting too, after a crash or a reboot).
	go func() {
		for range 40 {
			err := sitesSvc.RepairInterrupted(ctx, cut)
			if err == nil {
				return
			}
			log.Warn("repair of interrupted changes: waiting for the agent", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		}
	}()
	// After an update, put every site's configuration in line with what
	// this version writes. The agent may still be starting: try for a while.
	go func() {
		for range 40 {
			err := sitesSvc.RepairAfterUpdate(ctx, version.Version)
			if err == nil {
				return
			}
			log.Warn("repair after update: waiting for the agent", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		}
	}()
	secSvc := security.New(security.Config{DB: p.db, Agent: agentc, Jobs: runner, Sites: sitesSvc, Alerts: engine, Log: log.With("component", "security")})
	if err := secSvc.Recover(ctx); err != nil {
		log.Error("marking interrupted malware scans", "err", err)
	}
	go secSvc.RunSchedule(ctx)
	go secSvc.RunWatch(ctx)
	backupSvc := backup.New(backup.Config{DB: p.db, Box: p.box, Agent: agentc, Jobs: runner, Sites: sitesSvc, Alerts: engine,
		Log: log.With("component", "backup"), DataDir: cfg.DataDir})
	if err := backupSvc.Recover(ctx); err != nil {
		log.Error("marking interrupted backups", "err", err)
	}
	go backupSvc.RunSchedule(ctx)
	panelPort := 8443
	if _, port, err := net.SplitHostPort(cfg.Listen); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			panelPort = n
		}
	}

	statsSvc := stats.New(stats.Config{
		DB: p.db, Agent: agentc, Log: log.With("component", "stats"),
		Sites: func(ctx context.Context) ([]stats.Site, error) {
			list, err := sitesSvc.List(ctx)
			out := []stats.Site{}
			for _, s := range list {
				if s.State == sites.StateActive || s.State == sites.StateError {
					out = append(out, api.StatsSite(s))
				}
			}
			return out, err
		},
	})
	go statsSvc.Run(ctx)

	usageSvc := diskusage.New(diskusage.Config{
		DB: p.db, Agent: agentc, Jobs: runner, Alerts: engine, Log: log.With("component", "usage"),
		Sites: func(ctx context.Context) ([]diskusage.Site, error) {
			list, err := sitesSvc.List(ctx)
			out := []diskusage.Site{}
			for _, s := range list {
				if s.State == sites.StateActive || s.State == sites.StateError {
					out = append(out, api.UsageSite(s))
				}
			}
			return out, err
		},
		Backups: func(ctx context.Context) (map[string][]diskusage.BackupSize, error) {
			all, err := backupSvc.SiteSizes(ctx)
			out := make(map[string][]diskusage.BackupSize, len(all))
			for slug, list := range all {
				for _, b := range list {
					out[slug] = append(out[slug], diskusage.BackupSize(b))
				}
			}
			return out, err
		},
	})
	go usageSvc.Run(ctx)

	apiSrv := api.New(api.Deps{
		Sites: sitesSvc, Jobs: runner, Security: secSvc, Backups: backupSvc, PanelPort: panelPort,
		Log: log, Agent: agentc, UI: web.Dist(), Auth: p.auth, Audit: p.audit, Metrics: msvc, Alerts: engine,
		AuthLogPath: filepath.Join(cfg.LogDir, "auth.log"), Stats: statsSvc, Usage: usageSvc,
	})
	go apiSrv.RunPMASweeper(ctx)
	handler := apiSrv.Handler()
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		TLSConfig:         tlsutil.ServerConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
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
	err = srv.Shutdown(shutdownCtx)
	// Give running jobs a moment to finish so their record is complete.
	done := make(chan struct{})
	go func() { runner.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		log.Warn("jobs still running at shutdown; they will be marked interrupted")
	}
	return err
}
