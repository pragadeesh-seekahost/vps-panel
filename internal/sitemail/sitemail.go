// Package sitemail is the panel's side of website email: the owner's email service that every
// website on the server sends through, its settings, and what happened to each email.
package sitemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/relay"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
	"github.com/pragadeesh-seekahost/vps-panel/internal/smtpclient"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

const JobTarget = "mail"

type Service struct {
	db    *store.DB
	agent Agent
	jobs  *jobs.Runner
	sites *sites.Service
	box   *secretbox.Box
	log   *slog.Logger
	now   func() time.Time
	// check signs in to the email service before its settings are used.
	check func(ctx context.Context, s relay.Settings) error
}

type Config struct {
	DB    *store.DB
	Agent Agent
	Jobs  *jobs.Runner
	Sites *sites.Service
	Box   *secretbox.Box
	Log   *slog.Logger
}

func New(c Config) *Service {
	return &Service{db: c.DB, agent: c.Agent, jobs: c.Jobs, sites: c.Sites, box: c.Box, log: c.Log, now: time.Now, check: signIn}
}

// Status is website email as the page shows it. The password never leaves the panel.
type Status struct {
	Enabled  bool                  `json:"enabled"`
	Settings *relay.Settings       `json:"settings,omitempty"`
	Server   agentproto.MailStatus `json:"server"`
}

var mailAAD = []byte("mail_relay")

func (svc *Service) load(ctx context.Context) (*relay.Settings, bool, error) {
	var enc []byte
	var enabled int
	err := svc.db.QueryRowContext(ctx, `SELECT config_enc, enabled FROM mail_relay WHERE id = 1`).Scan(&enc, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	plain, err := svc.box.Open(enc, mailAAD)
	if err != nil {
		return nil, false, err
	}
	var s relay.Settings
	if err := json.Unmarshal(plain, &s); err != nil {
		return nil, false, err
	}
	return &s, enabled == 1, nil
}

func (svc *Service) save(ctx context.Context, s relay.Settings, enabled bool) error {
	b, _ := json.Marshal(s)
	enc, err := svc.box.Seal(b, mailAAD)
	if err != nil {
		return err
	}
	_, err = svc.db.ExecContext(ctx, `INSERT INTO mail_relay (id, config_enc, enabled, updated_at) VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET config_enc = excluded.config_enc, enabled = excluded.enabled, updated_at = excluded.updated_at`,
		enc, boolInt(enabled), svc.now().Unix())
	return err
}

func (svc *Service) setEnabled(ctx context.Context, enabled bool) error {
	_, err := svc.db.ExecContext(ctx, `UPDATE mail_relay SET enabled = ?, updated_at = ? WHERE id = 1`, boolInt(enabled), svc.now().Unix())
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (svc *Service) Status(ctx context.Context) (Status, error) {
	s, enabled, err := svc.load(ctx)
	if err != nil {
		return Status{}, err
	}
	st := Status{Enabled: enabled, Settings: s}
	if s != nil {
		s.Password = ""
	}
	err = svc.agent.Call(ctx, agentproto.OpMailStatus, nil, &st.Server)
	return st, err
}

// TurnOn signs in to the email service with in, and only then installs the mail relay where
// needed and switches it to in. An empty password keeps the saved one.
func (svc *Service) TurnOn(ctx context.Context, actorID int64, in relay.Settings) (jobs.Job, error) {
	s := relay.Normalize(in)
	if s.Password == "" {
		saved, _, err := svc.load(ctx)
		if err != nil {
			return jobs.Job{}, err
		}
		if saved != nil && saved.Host == s.Host && saved.Username == s.Username {
			s.Password = saved.Password
		}
	}
	if err := relay.Validate(s); err != nil {
		return jobs.Job{}, err
	}
	if err := svc.check(ctx, s); err != nil {
		return jobs.Job{}, fault.Invalid("The panel could not sign in to " + s.Host + ": " + relay.Explain(err.Error()) + " Nothing was changed.")
	}
	var st agentproto.MailStatus
	if err := svc.agent.Call(ctx, agentproto.OpMailStatus, nil, &st); err != nil {
		return jobs.Job{}, err
	}
	var steps []jobs.Step
	if !st.Installed {
		steps = append(steps, jobs.Step{Name: "Install the mail relay", Run: func(ctx context.Context, p *jobs.Progress) error {
			var out agentproto.CommandOutput
			err := svc.agent.Call(ctx, agentproto.OpMailInstall, nil, &out)
			if out.Output != "" {
				p.Logf("%s", out.Output)
			}
			return err
		}})
	}
	steps = append(steps, jobs.Step{Name: "Send website email through " + s.Host, Run: func(ctx context.Context, _ *jobs.Progress) error {
		if err := svc.agent.Call(ctx, agentproto.OpMailApply, agentproto.MailApplyParams{Relay: &s}, nil); err != nil {
			return err
		}
		return svc.save(ctx, s, true)
	}})
	return svc.jobs.SubmitTimeout(ctx, 20*time.Minute, "mail.on", JobTarget, "Turn on website email", actorID, steps, nil)
}

// TurnOff makes the mail relay refuse every email, saying website email is off, and forgets
// nothing: the settings stay for turning it on again.
func (svc *Service) TurnOff(ctx context.Context) error {
	var st agentproto.MailStatus
	if err := svc.agent.Call(ctx, agentproto.OpMailStatus, nil, &st); err != nil {
		return err
	}
	if st.Installed {
		if err := svc.agent.Call(ctx, agentproto.OpMailApply, agentproto.MailApplyParams{}, nil); err != nil {
			return err
		}
	}
	return svc.setEnabled(ctx, false)
}

// Sync writes the saved settings again, so a panel upgrade that changes how they are written
// reaches the server.
func (svc *Service) Sync(ctx context.Context) error {
	s, enabled, err := svc.load(ctx)
	if err != nil || !enabled {
		return err
	}
	return svc.agent.Call(ctx, agentproto.OpMailApply, agentproto.MailApplyParams{Relay: s}, nil)
}

// signIn connects as the mail relay will and asks to send from the send-from address, which some
// services refuse at once when it is not one the account may use.
func signIn(ctx context.Context, s relay.Settings) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cl, err := smtpclient.Dial(ctx, smtpclient.Server{Host: s.Host, Port: s.Port, Security: s.Security, Username: s.Username, Password: s.Password})
	if err != nil {
		return err
	}
	defer cl.Close()
	if err := cl.Mail(s.From); err != nil {
		return err
	}
	if err := cl.Reset(); err != nil {
		return err
	}
	return cl.Quit()
}
