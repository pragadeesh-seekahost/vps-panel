// Package sites manages websites from the panel's side: it keeps the sites
// table, turns requests into validated specs and runs the agent operations
// that build them as background jobs.
package sites

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

// Agent is the subset of the agent client the service needs.
type Agent interface {
	Call(ctx context.Context, op string, params, result any) error
}

const (
	StateCreating = "creating"
	StateActive   = "active"
	StateError    = "error"
	StateDeleting = "deleting"

	SSLNone    = "none"
	SSLPending = "pending"
	SSLActive  = "active"
	SSLError   = "error"
)

type Site struct {
	ID          int64     `json:"id"`
	Domain      string    `json:"domain"`         // ASCII (punycode)
	Display     string    `json:"display_domain"` // Unicode form for people
	Slug        string    `json:"slug"`
	SystemUser  string    `json:"system_user"`
	DocRoot     string    `json:"doc_root"`
	Kind        string    `json:"kind"`
	PHP         string    `json:"php,omitempty"`
	WWW         string    `json:"www"`
	Aliases     []string  `json:"aliases"`
	State       string    `json:"state"`
	SSLState    string    `json:"ssl_state"`
	SSLExpires  time.Time `json:"ssl_expires,omitzero"`
	SSLError    string    `json:"ssl_error,omitempty"`
	SSLHosts    []string  `json:"ssl_hosts"`
	SSLSource   string    `json:"ssl_source"` // letsencrypt, custom or "" (none)
	ForceHTTPS  bool      `json:"force_https"`
	SSHMode     string    `json:"ssh_mode"` // none, sftp or shell
	SSHPassword bool      `json:"ssh_password"`
	// PHPSettings are the PHP site's limits (the defaults until changed).
	PHPSettings *agentproto.PHPSettings `json:"php_settings,omitempty"`
	// App is a Node.js or Python site's app (without its variables' values).
	App       *AppInfo  `json:"app,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// Busy is true while a job is working on the site.
	Busy bool `json:"busy"`
	// StagingOf is the live site this one is a staging copy of (0: none).
	StagingOf int64 `json:"staging_of,omitempty"`
	// Redirects send paths of the site elsewhere, in the order shown.
	Redirects []agentproto.Redirect `json:"redirects"`

	appEnvSealed []byte
	appEnv       map[string]string // opened by the service
}

// AppInfo is an app's settings as stored (the variables' names only).
type AppInfo struct {
	Version  string   `json:"version,omitempty"`
	Command  string   `json:"command"`
	Port     int      `json:"port"`
	MemoryMB int      `json:"memory_mb"`
	EnvNames []string `json:"env_names"`
}

func (s Site) spec() agentproto.SiteSpec {
	return agentproto.SiteSpec{
		Slug: s.Slug, Domain: s.Domain, Aliases: slices.Clone(s.Aliases), Kind: s.Kind, PHP: s.PHP, WWW: s.WWW,
		TLS: s.SSLState == SSLActive || (s.SSLState == SSLError && !s.SSLExpires.IsZero()), ForceHTTPS: s.ForceHTTPS,
		PHPSettings: s.PHPSettings,
		App:         s.appSpec(),
		NoIndex:     s.StagingOf != 0,
		Redirects:   slices.Clone(s.Redirects),
	}
}

func (s Site) appSpec() *agentproto.AppSpec {
	if s.App == nil {
		return nil
	}
	return &agentproto.AppSpec{Version: s.App.Version, Command: s.App.Command, Port: s.App.Port, MemoryMB: s.App.MemoryMB, Env: s.appEnv}
}

func (s Site) target() string { return "site:" + s.Slug }

type Config struct {
	DB    *store.DB
	Agent Agent
	Jobs  *jobs.Runner
	Log   *slog.Logger
	ACME  *ACME // nil disables certificates
	// Box seals apps' environment variables.
	Box *secretbox.Box
}

type Service struct {
	db    *store.DB
	agent Agent
	jobs  *jobs.Runner
	log   *slog.Logger
	acme  *ACME
	box   *secretbox.Box
	now   func() time.Time

	// changeMu makes "check the names are free, save, start the job" one
	// step for creating, changing and deleting sites: two requests at once
	// can neither claim the same host name nor save settings that a job
	// started in between never applies.
	changeMu sync.Mutex
}

func New(c Config) *Service {
	return &Service{db: c.DB, agent: c.Agent, jobs: c.Jobs, log: c.Log, acme: c.ACME, box: c.Box, now: time.Now}
}

// NormalizeDomain turns what a person typed into the ASCII host name the
// server uses: it drops a scheme, path, port and trailing dot, lowercases
// and IDNA-encodes.
func NormalizeDomain(in string) (string, error) {
	d := strings.TrimSpace(in)
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if h, _, ok := strings.Cut(d, ":"); ok {
		d = h
	}
	d = strings.TrimSuffix(d, ".")
	ascii, err := idna.Lookup.ToASCII(d)
	if err != nil {
		return "", fault.Invalid(fmt.Sprintf("%q is not a valid domain name", in))
	}
	ascii = strings.ToLower(ascii)
	if err := stack.ValidDomain(ascii); err != nil {
		return "", fault.Invalid(err.Error())
	}
	return ascii, nil
}

func display(ascii string) string {
	if u, err := idna.Display.ToUnicode(ascii); err == nil {
		return u
	}
	return ascii
}

const siteCols = `id, domain, slug, system_user, kind, php_version, www, state, ssl_state, ssl_expires, ssl_error, ssl_hosts, force_https, ssh_mode, ssh_password, php_settings, ssl_source, app, app_env, created_at, COALESCE(staging_of, 0)`

func scanSite(sc interface{ Scan(...any) error }) (Site, error) {
	var s Site
	var sslExp, created int64
	var force, sshPW int
	var hosts, phpJSON, appJSON string
	if err := sc.Scan(&s.ID, &s.Domain, &s.Slug, &s.SystemUser, &s.Kind, &s.PHP, &s.WWW, &s.State,
		&s.SSLState, &sslExp, &s.SSLError, &hosts, &force, &s.SSHMode, &sshPW, &phpJSON, &s.SSLSource, &appJSON, &s.appEnvSealed, &created, &s.StagingOf); err != nil {
		return s, err
	}
	if stack.IsAppKind(s.Kind) {
		app := AppInfo{EnvNames: []string{}}
		// Damaged settings are an error, never defaults: a repair would
		// otherwise write the defaults over the site's real settings.
		if appJSON != "" {
			if err := json.Unmarshal([]byte(appJSON), &app); err != nil {
				return s, fmt.Errorf("the stored app settings of %s are damaged: %w", s.Domain, err)
			}
		}
		if app.EnvNames == nil {
			app.EnvNames = []string{}
		}
		s.App = &app
	}
	if s.Kind == "php" {
		php := stack.DefaultPHPSettings()
		if phpJSON != "" {
			if err := json.Unmarshal([]byte(phpJSON), &php); err != nil {
				return s, fmt.Errorf("the stored PHP settings of %s are damaged: %w", s.Domain, err)
			}
		}
		s.PHPSettings = &php
	}
	s.Display = display(s.Domain)
	s.DocRoot = stack.DocRoot(s.Slug)
	if sslExp > 0 {
		s.SSLExpires = time.Unix(sslExp, 0).UTC()
	}
	s.SSLHosts = strings.Fields(hosts)
	s.ForceHTTPS = force != 0
	s.SSHPassword = sshPW != 0
	s.CreatedAt = time.Unix(created, 0).UTC()
	s.Aliases = []string{}
	return s, nil
}

func (svc *Service) aliases(ctx context.Context) (map[int64][]string, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT site_id, name FROM site_aliases ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], name)
	}
	return out, rows.Err()
}

// redirects returns the redirects of one site, or of every site (siteID 0).
func (svc *Service) redirects(ctx context.Context, siteID int64) (map[int64][]agentproto.Redirect, error) {
	q := `SELECT site_id, source, target, code FROM site_redirects`
	args := []any{}
	if siteID != 0 {
		q += ` WHERE site_id = ?`
		args = append(args, siteID)
	}
	rows, err := svc.db.QueryContext(ctx, q+` ORDER BY site_id, position`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]agentproto.Redirect{}
	for rows.Next() {
		var id int64
		var r agentproto.Redirect
		if err := rows.Scan(&id, &r.From, &r.To, &r.Code); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// Serving lists the sites that are set up on the server.
func (svc *Service) Serving(ctx context.Context) ([]Site, error) {
	list, err := svc.List(ctx)
	return slices.DeleteFunc(list, func(s Site) bool { return s.State != StateActive && s.State != StateError }), err
}

// List returns every site, ordered by domain.
func (svc *Service) List(ctx context.Context) ([]Site, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT `+siteCols+` FROM sites ORDER BY domain`)
	if err != nil {
		return nil, err
	}
	var out []Site
	for rows.Next() {
		s, err := scanSite(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	al, err := svc.aliases(ctx)
	if err != nil {
		return nil, err
	}
	rd, err := svc.redirects(ctx, 0)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if a := al[out[i].ID]; a != nil {
			out[i].Aliases = a
		}
		out[i].Redirects = rd[out[i].ID]
		if out[i].Redirects == nil {
			out[i].Redirects = []agentproto.Redirect{}
		}
		if err := svc.openAppEnv(&out[i]); err != nil {
			return nil, err
		}
		out[i].Busy = svc.jobs.Busy(out[i].target())
	}
	if out == nil {
		out = []Site{}
	}
	return out, nil
}

// Get returns one site.
func (svc *Service) Get(ctx context.Context, id int64) (Site, error) {
	s, err := scanSite(svc.db.QueryRowContext(ctx, `SELECT `+siteCols+` FROM sites WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, fault.ErrNotFound
	}
	if err != nil {
		return s, err
	}
	rows, err := svc.db.QueryContext(ctx, `SELECT name FROM site_aliases WHERE site_id = ? ORDER BY name`, id)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return s, err
		}
		s.Aliases = append(s.Aliases, n)
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	rd, err := svc.redirects(ctx, id)
	if err != nil {
		return s, err
	}
	s.Redirects = rd[id]
	if s.Redirects == nil {
		s.Redirects = []agentproto.Redirect{}
	}
	s.Busy = svc.jobs.Busy(s.target())
	if err := svc.openAppEnv(&s); err != nil {
		return s, err
	}
	return s, rows.Err()
}

// hostsInUse maps every host name served by a site other than exceptID to
// that site's domain.
func (svc *Service) hostsInUse(ctx context.Context, exceptID int64) (map[string]string, error) {
	all, err := svc.List(ctx)
	if err != nil {
		return nil, err
	}
	used := map[string]string{}
	for _, s := range all {
		if s.ID == exceptID {
			continue
		}
		for _, h := range stack.CertHosts(s.spec()) {
			used[h] = s.Domain
		}
		// The www counterpart is reserved even when www handling is off.
		used["www."+s.Domain] = s.Domain
		used[s.Domain] = s.Domain
	}
	return used, nil
}

func (svc *Service) checkFree(ctx context.Context, spec agentproto.SiteSpec, exceptID int64) error {
	used, err := svc.hostsInUse(ctx, exceptID)
	if err != nil {
		return err
	}
	for _, h := range stack.CertHosts(spec) {
		if owner, ok := used[h]; ok {
			return fault.Invalid(fmt.Sprintf("%s is already used by the site %s", display(h), display(owner)))
		}
	}
	return nil
}

func (svc *Service) normalizeAliases(in []string, domain string) ([]string, error) {
	var out []string
	for _, a := range in {
		if strings.TrimSpace(a) == "" {
			continue
		}
		n, err := NormalizeDomain(a)
		if err != nil {
			return nil, err
		}
		if n == domain || n == "www."+domain {
			continue // already served through the www setting
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// Stack reports what is installed.
func (svc *Service) Stack(ctx context.Context) (agentproto.StackStatus, error) {
	var st agentproto.StackStatus
	err := svc.agent.Call(ctx, agentproto.OpStackStatus, nil, &st)
	return st, err
}

func (svc *Service) checkStack(ctx context.Context, spec agentproto.SiteSpec) error {
	st, err := svc.Stack(ctx)
	if err != nil {
		return err
	}
	if !st.Nginx.Installed {
		return fault.Invalid("Install the web server (Nginx) first.")
	}
	if spec.Kind == "php" {
		for _, p := range st.PHP {
			if p.Version == spec.PHP && !p.Installed {
				return fault.Invalid(fmt.Sprintf("PHP %s is not installed. Install it on the web stack page first.", spec.PHP))
			}
		}
	}
	return nil
}

// Recover runs at start-up: work that a restart cut short is marked failed
// so the owner can retry it.
func (svc *Service) Recover(ctx context.Context) error {
	if _, err := svc.db.ExecContext(ctx, `UPDATE sites SET state = 'error' WHERE state IN ('creating', 'deleting')`); err != nil {
		return err
	}
	_, err := svc.db.ExecContext(ctx, `UPDATE sites SET ssl_state = 'error', ssl_error = 'The panel restarted while the certificate was being issued.' WHERE ssl_state = 'pending'`)
	return err
}
