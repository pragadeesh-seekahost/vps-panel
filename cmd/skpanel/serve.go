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
	"slices"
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
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/security"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sitemail"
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

type panel struct {
	box   *secretbox.Box
	db    *store.DB
	audit *audit.Log
	auth  *auth.Service
}

const keepHistory = 365 * 24 * time.Hour

func (p *panel) housekeep(ctx context.Context) error {
	cutoff := time.Now().Add(-keepHistory)
	_, auditErr := p.audit.Prune(ctx, cutoff)
	return errors.Join(p.auth.Cleanup(ctx), p.db.PruneHistory(ctx, cutoff), auditErr)
}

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

	// The room kept for a full disk is released before this starts: see `skpanel db make-room`.
	p, err := openPanel(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer p.db.Close()
	go keepReserve(ctx, cfg.DataDir, log)
	if err := p.auth.EnsureClaimToken(ctx); err != nil {
		return fmt.Errorf("claim code: %w", err)
	}
	if claimed, _ := p.auth.IsClaimed(ctx); !claimed {
		log.Info("server is not claimed yet; run `sudo skpanel claim-token` to see the claim code")
	}
	mstore, err := metrics.OpenStore(ctx, filepath.Join(cfg.DataDir, "metrics.db"))
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	defer mstore.Close()
	a, err := newApp(ctx, cfg, log, p, mstore)
	if err != nil {
		return err
	}
	go schedule.Run(ctx, log, a.tasks())
	go a.repairAfterStart(ctx)
	return a.serve(ctx)
}

type app struct {
	cfg         config.Config
	log         *slog.Logger
	panel       *panel
	interrupted []jobs.Job
	jobs        *jobs.Runner
	metrics     *metrics.Service
	alerts      *alerts.Engine
	sites       *sites.Service
	security    *security.Service
	mail        *sitemail.Service
	backups     *backup.Service
	stats       *stats.Service
	usage       *diskusage.Service
	api         *api.Server
}

func newApp(ctx context.Context, cfg config.Config, log *slog.Logger, p *panel, mstore *metrics.Store) (*app, error) {
	a := &app{cfg: cfg, log: log, panel: p, jobs: jobs.NewRunner(p.db, log.With("component", "jobs"))}
	agent := agentclient.New(cfg.AgentSocket)
	a.metrics = metrics.NewService(mstore, metrics.NewCollector("/"))
	host, _ := os.Hostname()
	a.alerts = alerts.NewEngine(alerts.Config{
		DB: p.db, Box: p.box, Log: log.With("component", "alerts"), Server: host, Latest: a.metrics.Latest,
		Services: func(ctx context.Context) ([]agentproto.ServiceStatus, error) {
			var res agentproto.ServiceListResult
			err := agent.Call(ctx, agentproto.OpServiceList, nil, &res)
			return res.Services, err
		},
	})
	acmeHTTP, err := acmeHTTPClient(cfg.ACME.CAFile)
	if err != nil {
		return nil, err
	}
	a.sites = sites.New(sites.Config{
		DB: p.db, Agent: agent, Jobs: a.jobs, Log: log.With("component", "sites"), Box: p.box,
		ACME: sites.NewACME(sites.ACMEConfig{
			DirectoryURL: cfg.ACME.DirectoryURL, AccountKeyFile: filepath.Join(cfg.DataDir, "acme-account.key"),
			HTTPClient: acmeHTTP, SkipPreflight: cfg.ACME.SkipPreflight,
		}),
	})
	a.security = security.New(security.Config{DB: p.db, Agent: agent, Jobs: a.jobs, Sites: a.sites, Alerts: a.alerts, Log: log.With("component", "security")})
	a.mail = sitemail.New(sitemail.Config{DB: p.db, Box: p.box, Agent: agent, Jobs: a.jobs, Sites: a.sites, Log: log.With("component", "mail")})
	a.backups = backup.New(backup.Config{DB: p.db, Box: p.box, Agent: agent, Jobs: a.jobs, Sites: a.sites, Alerts: a.alerts,
		Log: log.With("component", "backup"), DataDir: cfg.DataDir})
	a.stats = stats.New(stats.Config{DB: p.db, Agent: agent, Log: log.With("component", "stats"), Sites: a.sites.Serving})
	a.usage = diskusage.New(diskusage.Config{DB: p.db, Agent: agent, Jobs: a.jobs, Alerts: a.alerts, Log: log.With("component", "usage"),
		Sites: a.sites.Serving, Backups: a.backups.SiteSizes})
	a.api = api.New(api.Deps{
		Sites: a.sites, Jobs: a.jobs, Security: a.security, Mail: a.mail, Backups: a.backups, PanelPort: panelPort(cfg.Listen),
		Log: log, Agent: agent, UI: web.Dist(), Auth: p.auth, Audit: p.audit, Metrics: a.metrics, Alerts: a.alerts,
		AuthLogPath: filepath.Join(cfg.LogDir, "auth.log"), Stats: a.stats, Usage: a.usage,
	})
	a.recover(ctx)
	return a, nil
}

// A failed recovery (a full disk) must not stop the start: the owner needs the panel to see why.
func (a *app) recover(ctx context.Context) {
	var err error
	if a.interrupted, err = a.jobs.Recover(ctx); err != nil {
		a.log.Error("marking interrupted jobs", "err", err)
	}
	if err := a.sites.Recover(ctx); err != nil {
		a.log.Error("marking interrupted site changes", "err", err)
	}
	if err := a.security.Recover(ctx); err != nil {
		a.log.Error("marking interrupted malware scans", "err", err)
	}
	if err := a.backups.Recover(ctx); err != nil {
		a.log.Error("marking interrupted backups", "err", err)
	}
}

func (a *app) tasks() []schedule.Task {
	return slices.Concat(
		[]schedule.Task{{Name: "clean-up", First: 10 * time.Minute, Every: 10 * time.Minute, Run: a.panel.housekeep}},
		a.metrics.Tasks(), a.alerts.Tasks(), a.sites.Tasks(), a.security.Tasks(), a.backups.Tasks(),
		a.stats.Tasks(), a.usage.Tasks(), a.api.Tasks(),
	)
}

func (a *app) repairAfterStart(ctx context.Context) {
	schedule.Retry(ctx, a.log, "repair of interrupted changes", 40, 15*time.Second, func(ctx context.Context) error {
		return a.sites.RepairInterrupted(ctx, a.interrupted)
	})
	schedule.Retry(ctx, a.log, "repair after update", 40, 15*time.Second, func(ctx context.Context) error {
		return a.sites.RepairAfterUpdate(ctx, version.Version)
	})
	schedule.Retry(ctx, a.log, "website email settings", 40, 15*time.Second, a.mail.Sync)
}

func (a *app) serve(ctx context.Context) error {
	certPath, keyPath, err := tlsutil.EnsureSelfSigned(a.cfg.TLSDir, tlsutil.LocalHosts(), time.Now())
	if err != nil {
		return fmt.Errorf("tls: %w", err)
	}
	if fp, err := tlsutil.Fingerprint(certPath); err == nil {
		a.log.Info("panel certificate", "sha256", fp)
	}
	srv := &http.Server{
		Addr:              a.cfg.Listen,
		Handler:           a.api.Handler(),
		TLSConfig:         tlsutil.ServerConfig(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(a.log.Handler(), slog.LevelWarn),
	}
	errc := make(chan error, 1)
	go func() {
		a.log.Info("panel listening", "addr", a.cfg.Listen, "version", version.Version)
		errc <- srv.ListenAndServeTLS(certPath, keyPath)
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	a.log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	a.waitForJobs(30 * time.Second)
	return err
}

func (a *app) waitForJobs(limit time.Duration) {
	done := make(chan struct{})
	go func() { a.jobs.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
		a.log.Warn("jobs still running at shutdown; they will be marked interrupted")
	}
}

func panelPort(listen string) int {
	if _, port, err := net.SplitHostPort(listen); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			return n
		}
	}
	return 8443
}

// keepReserve makes the room kept for a full disk again once the disk has space; see store.ReserveSize.
func keepReserve(ctx context.Context, dir string, log *slog.Logger) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if made, err := store.KeepReserve(dir); err != nil {
			log.Warn("could not keep room in reserve for a full disk", "err", err)
		} else if made {
			log.Info("room kept in reserve for a full disk", "bytes", store.ReserveSize)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
