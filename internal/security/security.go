// Package security is the panel's side of server protection: the security
// score and its one-click fixes, the firewall, Fail2ban and SSH settings
// (carried out by the agent), and malware scans with their findings.
package security

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/alerts"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// Agent is the subset of agentclient.Client the service needs.
type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

// Invalid is an error written for the user (HTTP 422).
type Invalid string

func (e Invalid) Error() string { return string(e) }

var ErrNotFound = errors.New("not found")

const (
	// JobTarget serialises installs and updates (one apt run at a time).
	JobTarget = "security"
	// ScanTarget serialises malware scans: the scanner needs about 1 GB of
	// memory while it runs.
	ScanTarget = "malware"
)

type Service struct {
	db     *store.DB
	agent  Agent
	jobs   *jobs.Runner
	sites  *sites.Service
	alerts *alerts.Engine
	log    *slog.Logger
	now    func() time.Time
}

type Config struct {
	DB     *store.DB
	Agent  Agent
	Jobs   *jobs.Runner
	Sites  *sites.Service
	Alerts *alerts.Engine
	Log    *slog.Logger
}

func New(c Config) *Service {
	return &Service{db: c.DB, agent: c.Agent, jobs: c.Jobs, sites: c.Sites, alerts: c.Alerts, log: c.Log, now: time.Now}
}

// ------------------------------------------------------------ settings

func (svc *Service) getSetting(ctx context.Context, key string, v any) (bool, error) {
	var raw string
	err := svc.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (svc *Service) setSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = svc.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// ------------------------------------------------------------ tools and updates

var toolNames = map[string]string{"ufw": "the firewall (UFW)", "fail2ban": "Fail2ban", "clamav": "the malware scanner (ClamAV)"}

// Install installs a security tool in the background.
func (svc *Service) Install(ctx context.Context, actorID int64, tool string) (jobs.Job, error) {
	name, ok := toolNames[tool]
	if !ok {
		return jobs.Job{}, Invalid("unknown tool")
	}
	return svc.jobs.SubmitTimeout(ctx, 40*time.Minute, "security.install", JobTarget, "Install "+name, actorID, []jobs.Step{{
		Name: "Install " + name,
		Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := svc.agent.Call(ctx, agentproto.OpSecurityInstall, agentproto.SecurityInstallParams{Tool: tool}, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			return err
		},
	}}, nil)
}

// SetAutoUpdates turns automatic security updates on or off.
func (svc *Service) SetAutoUpdates(ctx context.Context, on bool) error {
	action := "auto_off"
	if on {
		action = "auto_on"
	}
	var out agentproto.CommandOutput
	return svc.agent.Call(ctx, agentproto.OpSecurityUpdates, agentproto.SecurityUpdatesParams{Action: action}, &out)
}

// InstallUpdates installs every pending package update in the background.
func (svc *Service) InstallUpdates(ctx context.Context, actorID int64) (jobs.Job, error) {
	return svc.jobs.SubmitTimeout(ctx, time.Hour, "security.updates", JobTarget, "Install system updates", actorID, []jobs.Step{{
		Name: "Install updates",
		Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := svc.agent.Call(ctx, agentproto.OpSecurityUpdates, agentproto.SecurityUpdatesParams{Action: "install"}, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			return err
		},
	}}, nil)
}

// ------------------------------------------------------------ firewall

func (svc *Service) Firewall(ctx context.Context) (agentproto.FirewallStatus, error) {
	var st agentproto.FirewallStatus
	err := svc.agent.Call(ctx, agentproto.OpFirewallStatus, nil, &st)
	return st, err
}

func (svc *Service) FirewallChange(ctx context.Context, p agentproto.FirewallChangeParams) (agentproto.FirewallChangeResult, error) {
	var res agentproto.FirewallChangeResult
	err := svc.agent.Call(ctx, agentproto.OpFirewallChange, p, &res)
	return res, err
}

func (svc *Service) FirewallConfirm(ctx context.Context, id string) error {
	return svc.agent.Call(ctx, agentproto.OpFirewallConfirm, agentproto.FirewallConfirmParams{ID: id}, nil)
}

// ------------------------------------------------------------ fail2ban

func (svc *Service) Fail2ban(ctx context.Context) (agentproto.Fail2banStatus, error) {
	var st agentproto.Fail2banStatus
	err := svc.agent.Call(ctx, agentproto.OpFail2banStatus, nil, &st)
	return st, err
}

func (svc *Service) Fail2banApply(ctx context.Context, st agentproto.Fail2banSettings) error {
	if st.IgnoreIP == nil {
		st.IgnoreIP = []string{}
	}
	return svc.agent.Call(ctx, agentproto.OpFail2banApply, st, nil)
}

func (svc *Service) Fail2banUnban(ctx context.Context, jail, ip string) error {
	return svc.agent.Call(ctx, agentproto.OpFail2banUnban, agentproto.Fail2banUnbanParams{Jail: jail, IP: ip}, nil)
}

// ------------------------------------------------------------ SSH

func (svc *Service) SSH(ctx context.Context) (agentproto.SSHDStatus, error) {
	var st agentproto.SSHDStatus
	err := svc.agent.Call(ctx, agentproto.OpSSHDStatus, nil, &st)
	return st, err
}

func (svc *Service) SSHApply(ctx context.Context, p agentproto.SSHDApplyParams) error {
	return svc.agent.Call(ctx, agentproto.OpSSHDApply, p, nil)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// execLogged runs a status write whose failure must not stop the caller
// (the work it records is done) but must not vanish either: it is logged.
func (svc *Service) execLogged(ctx context.Context, query string, args ...any) {
	if _, err := svc.db.ExecContext(ctx, query, args...); err != nil {
		svc.log.Error("saving state", "query", firstWords(query), "err", err)
	}
}

// firstWords shortens a query for a log line.
func firstWords(q string) string {
	if len(q) > 60 {
		return q[:60] + "…"
	}
	return q
}
