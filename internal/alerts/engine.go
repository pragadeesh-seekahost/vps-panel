// Package alerts evaluates alert rules against live metrics and service
// state, records alert history and sends notifications.
package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/secretbox"
	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

const (
	EvalInterval = 30 * time.Second
	// resolveMargin keeps an alert firing until the value is this far under
	// the threshold, so a value hovering at the line does not flap.
	resolveMargin = 2.0
)

type Rule struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"` // metric or service
	Name       string  `json:"name"`
	Series     string  `json:"series,omitempty"`
	Threshold  float64 `json:"threshold"`
	ForSeconds int     `json:"for_seconds"`
	Severity   string  `json:"severity"`
	Enabled    bool    `json:"enabled"`
}

type Event struct {
	ID         int64     `json:"id"`
	RuleID     int64     `json:"rule_id"`
	Rule       string    `json:"rule"`
	Severity   string    `json:"severity"`
	Subject    string    `json:"subject"`
	State      string    `json:"state"`
	Value      float64   `json:"value"`
	Message    string    `json:"message"`
	StartedAt  time.Time `json:"started_at"`
	ResolvedAt time.Time `json:"resolved_at,omitzero"`
}

// ServiceLister reports managed services (through the agent).
type ServiceLister func(ctx context.Context) ([]agentproto.ServiceStatus, error)

type Engine struct {
	db       *store.DB
	box      *secretbox.Box
	sender   Sender
	services ServiceLister
	latest   func() metrics.Sample
	log      *slog.Logger
	server   string
	now      func() time.Time

	mu      sync.Mutex
	pending map[string]time.Time // rule:subject -> since when the condition holds
}

type Config struct {
	DB       *store.DB
	Box      *secretbox.Box
	Sender   Sender
	Services ServiceLister
	Latest   func() metrics.Sample
	Log      *slog.Logger
	Server   string // name used in notifications (hostname)
}

func NewEngine(c Config) *Engine {
	if c.Sender == nil {
		c.Sender = DefaultSender{}
	}
	return &Engine{db: c.DB, box: c.Box, sender: c.Sender, services: c.Services, latest: c.Latest,
		log: c.Log, server: c.Server, now: time.Now, pending: map[string]time.Time{}}
}

// Run evaluates rules every EvalInterval until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	t := time.NewTicker(EvalInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := e.Evaluate(ctx); err != nil {
				e.log.Warn("evaluate alerts", "err", err)
			}
		}
	}
}

// observation is one rule's condition for one subject.
type observation struct {
	subject string
	value   float64
	active  bool // condition currently true
	clear   bool // condition clearly false (past the resolve margin)
	text    string
}

// Evaluate checks every enabled rule once.
func (e *Engine) Evaluate(ctx context.Context) error {
	rules, err := e.Rules(ctx)
	if err != nil {
		return err
	}
	firing, err := e.firing(ctx)
	if err != nil {
		return err
	}
	sample := e.latest()
	var services []agentproto.ServiceStatus
	servicesOK := false
	now := e.now()

	for _, r := range rules {
		if !r.Enabled {
			e.clearPending(r.ID)
			continue
		}
		var obs []observation
		switch r.Kind {
		case "metric":
			if sample.Time.IsZero() || now.Sub(sample.Time) > 2*time.Minute {
				continue // no fresh data: neither fire nor resolve
			}
			obs = metricObservations(r, sample)
		case "service":
			if !servicesOK {
				if e.services == nil {
					continue
				}
				if services, err = e.services(ctx); err != nil {
					e.log.Warn("alerts: list services", "err", err)
					continue
				}
				servicesOK = true
			}
			obs = serviceObservations(services)
		}
		seen := map[string]bool{}
		for _, o := range obs {
			seen[o.subject] = true
			key := pendingKey(r.ID, o.subject)
			ev, isFiring := firing[key]
			switch {
			case o.active && !isFiring:
				e.mu.Lock()
				since, ok := e.pending[key]
				if !ok {
					since = now
					e.pending[key] = now
				}
				e.mu.Unlock()
				if now.Sub(since) >= time.Duration(r.ForSeconds)*time.Second {
					if err := e.fire(ctx, r, o, now); err != nil {
						return err
					}
				}
			case !o.active:
				e.mu.Lock()
				delete(e.pending, key)
				e.mu.Unlock()
				if isFiring && o.clear {
					if err := e.resolve(ctx, r, ev, o, now); err != nil {
						return err
					}
				}
			}
		}
		// A subject that disappeared (unmounted disk, removed service) resolves.
		for key, ev := range firing {
			if ev.RuleID == r.ID && !seen[ev.Subject] && strings.HasPrefix(key, strconv.FormatInt(r.ID, 10)+":") {
				if err := e.resolve(ctx, r, ev, observation{subject: ev.Subject, text: "no longer present"}, now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func pendingKey(ruleID int64, subject string) string {
	return strconv.FormatInt(ruleID, 10) + ":" + subject
}

func (e *Engine) clearPending(ruleID int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	prefix := strconv.FormatInt(ruleID, 10) + ":"
	for k := range e.pending {
		if strings.HasPrefix(k, prefix) {
			delete(e.pending, k)
		}
	}
}

var seriesLabel = map[string]string{
	metrics.CPUUsed: "CPU usage", metrics.MemUsedPct: "Memory usage", metrics.SwapUsedPct: "Swap usage",
	metrics.FSUsedPct: "Disk usage", metrics.FSInodesPct: "Inode usage",
}

func metricObservations(r Rule, s metrics.Sample) []observation {
	var out []observation
	add := func(subject, series string, v float64) {
		base, _, _ := strings.Cut(series, ":")
		label := seriesLabel[base]
		if label == "" {
			label = base
		}
		if subject != "" {
			label += " on " + subject
		}
		out = append(out, observation{
			subject: subject, value: v,
			active: v > r.Threshold, clear: v <= r.Threshold-resolveMargin,
			text: fmt.Sprintf("%s is %.1f%% (threshold %.0f%%).", label, v, r.Threshold),
		})
	}
	if prefix, ok := strings.CutSuffix(r.Series, ":*"); ok {
		for k, v := range s.Values {
			if mount, ok := strings.CutPrefix(k, prefix+":"); ok {
				add(mount, k, v)
			}
		}
		return out
	}
	if v, ok := s.Values[r.Series]; ok {
		add("", r.Series, v)
	}
	return out
}

// serviceObservations: a service enabled at boot should be running.
func serviceObservations(services []agentproto.ServiceStatus) []observation {
	var out []observation
	for _, s := range services {
		if s.UnitFileState != "enabled" {
			continue
		}
		down := s.ActiveState == "failed" || s.ActiveState == "inactive"
		out = append(out, observation{
			subject: s.Unit, active: down, clear: s.ActiveState == "active",
			text: fmt.Sprintf("%s is %s (it is set to start at boot).", s.Unit, s.ActiveState),
		})
	}
	return out
}

func (e *Engine) fire(ctx context.Context, r Rule, o observation, now time.Time) error {
	_, err := e.db.ExecContext(ctx, `INSERT INTO alert_events (rule_id, subject, state, value, message, started_at) VALUES (?, ?, 'firing', ?, ?, ?)`,
		r.ID, o.subject, o.value, o.text, now.Unix())
	if err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.pending, pendingKey(r.ID, o.subject))
	e.mu.Unlock()
	e.log.Info("alert firing", "rule", r.Name, "subject", o.subject, "value", o.value)
	e.notifyAll(Message{Server: e.server, Rule: r.Name, Subject: o.subject, Severity: r.Severity, State: "firing", Value: o.value, Text: o.text, Time: now})
	return nil
}

func (e *Engine) resolve(ctx context.Context, r Rule, ev Event, o observation, now time.Time) error {
	if _, err := e.db.ExecContext(ctx, `UPDATE alert_events SET state = 'resolved', resolved_at = ? WHERE id = ?`, now.Unix(), ev.ID); err != nil {
		return err
	}
	text := "Back to normal."
	if o.text != "" && o.subject == ev.Subject {
		text = "Back to normal: " + o.text
	}
	e.log.Info("alert resolved", "rule", r.Name, "subject", ev.Subject)
	e.notifyAll(Message{Server: e.server, Rule: r.Name, Subject: ev.Subject, Severity: r.Severity, State: "resolved", Value: o.value, Text: text, Time: now})
	return nil
}

// firing returns currently firing events keyed by rule:subject.
func (e *Engine) firing(ctx context.Context) (map[string]Event, error) {
	evs, err := e.Events(ctx, true, 1000)
	if err != nil {
		return nil, err
	}
	out := map[string]Event{}
	for _, ev := range evs {
		out[pendingKey(ev.RuleID, ev.Subject)] = ev
	}
	return out, nil
}

// ------------------------------------------------------------ rules

func (e *Engine) Rules(ctx context.Context) ([]Rule, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT id, kind, name, series, threshold, for_seconds, severity, enabled FROM alert_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var r Rule
		var en int
		if err := rows.Scan(&r.ID, &r.Kind, &r.Name, &r.Series, &r.Threshold, &r.ForSeconds, &r.Severity, &en); err != nil {
			return nil, err
		}
		r.Enabled = en == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

var ErrNotFound = errors.New("not found")

// UpdateRule changes a rule's switch, threshold and duration.
func (e *Engine) UpdateRule(ctx context.Context, id int64, enabled bool, threshold float64, forSeconds int) (Rule, error) {
	if forSeconds < 0 || forSeconds > 86400 {
		return Rule{}, errors.New("duration must be between 0 seconds and 24 hours")
	}
	var kind string
	if err := e.db.QueryRowContext(ctx, `SELECT kind FROM alert_rules WHERE id = ?`, id).Scan(&kind); errors.Is(err, sql.ErrNoRows) {
		return Rule{}, ErrNotFound
	} else if err != nil {
		return Rule{}, err
	}
	if kind == "metric" && (threshold < 1 || threshold > 100) {
		return Rule{}, errors.New("threshold must be between 1 and 100 percent")
	}
	en := 0
	if enabled {
		en = 1
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE alert_rules SET enabled = ?, threshold = ?, for_seconds = ? WHERE id = ?`, en, threshold, forSeconds, id); err != nil {
		return Rule{}, err
	}
	e.clearPending(id)
	rules, err := e.Rules(ctx)
	if err != nil {
		return Rule{}, err
	}
	for _, r := range rules {
		if r.ID == id {
			return r, nil
		}
	}
	return Rule{}, ErrNotFound
}

// Events returns alert history, newest first (only firing ones if onlyFiring).
func (e *Engine) Events(ctx context.Context, onlyFiring bool, limit int) ([]Event, error) {
	q := `SELECT ev.id, ev.rule_id, r.name, r.severity, ev.subject, ev.state, ev.value, ev.message, ev.started_at, ev.resolved_at
		FROM alert_events ev JOIN alert_rules r ON r.id = ev.rule_id`
	if onlyFiring {
		q += ` WHERE ev.state = 'firing'`
	}
	q += ` ORDER BY ev.started_at DESC, ev.id DESC LIMIT ?`
	rows, err := e.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var ev Event
		var started, resolved int64
		if err := rows.Scan(&ev.ID, &ev.RuleID, &ev.Rule, &ev.Severity, &ev.Subject, &ev.State, &ev.Value, &ev.Message, &started, &resolved); err != nil {
			return nil, err
		}
		ev.StartedAt = time.Unix(started, 0).UTC()
		if resolved > 0 {
			ev.ResolvedAt = time.Unix(resolved, 0).UTC()
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------ notifiers

type Notifier struct {
	ID         int64         `json:"id"`
	Kind       string        `json:"kind"`
	Name       string        `json:"name"`
	Config     ChannelConfig `json:"config"` // redacted when listed
	Enabled    bool          `json:"enabled"`
	LastSentAt time.Time     `json:"last_sent_at,omitzero"`
	LastError  string        `json:"last_error,omitempty"`
}

func notifierAAD(id int64) []byte { return []byte("notifier:" + strconv.FormatInt(id, 10)) }

func (e *Engine) seal(id int64, c ChannelConfig) ([]byte, error) {
	b, _ := json.Marshal(c)
	return e.box.Seal(b, notifierAAD(id))
}

// AddNotifier stores a channel; its secrets are encrypted at rest.
func (e *Engine) AddNotifier(ctx context.Context, kind, name string, c ChannelConfig) (Notifier, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return Notifier{}, errors.New("give the channel a name of up to 60 characters")
	}
	if err := c.Validate(kind); err != nil {
		return Notifier{}, err
	}
	var n Notifier
	err := e.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO notifiers (kind, name, config_enc, created_at) VALUES (?, ?, x'', ?)`, kind, name, e.now().Unix())
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		enc, err := e.seal(id, c)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE notifiers SET config_enc = ? WHERE id = ?`, enc, id); err != nil {
			return err
		}
		n = Notifier{ID: id, Kind: kind, Name: name, Config: c.Redacted(), Enabled: true}
		return nil
	})
	return n, err
}

func (e *Engine) DeleteNotifier(ctx context.Context, id int64) error {
	res, err := e.db.ExecContext(ctx, `DELETE FROM notifiers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (e *Engine) notifiers(ctx context.Context, onlyEnabled bool) ([]Notifier, error) {
	q := `SELECT id, kind, name, config_enc, enabled, last_sent_at, last_error FROM notifiers`
	if onlyEnabled {
		q += ` WHERE enabled = 1`
	}
	rows, err := e.db.QueryContext(ctx, q+` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notifier{}
	for rows.Next() {
		var n Notifier
		var enc []byte
		var en int
		var sent int64
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &enc, &en, &sent, &n.LastError); err != nil {
			return nil, err
		}
		pt, err := e.box.Open(enc, notifierAAD(n.ID))
		if err != nil {
			return nil, fmt.Errorf("notifier %d: %w", n.ID, err)
		}
		if err := json.Unmarshal(pt, &n.Config); err != nil {
			return nil, err
		}
		n.Enabled = en == 1
		if sent > 0 {
			n.LastSentAt = time.Unix(sent, 0).UTC()
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Notifiers lists channels with secrets masked.
func (e *Engine) Notifiers(ctx context.Context) ([]Notifier, error) {
	list, err := e.notifiers(ctx, false)
	for i := range list {
		list[i].Config = list[i].Config.Redacted()
	}
	return list, err
}

// TestNotifier sends a test message through one channel now.
func (e *Engine) TestNotifier(ctx context.Context, id int64) error {
	list, err := e.notifiers(ctx, false)
	if err != nil {
		return err
	}
	for _, n := range list {
		if n.ID == id {
			err := e.deliver(ctx, n, Message{Server: e.server, Rule: "Test notification", Severity: "warning", State: "test",
				Text: "This is a test from your server panel. Alerts will arrive here.", Time: e.now()})
			return err
		}
	}
	return ErrNotFound
}

func (e *Engine) deliver(ctx context.Context, n Notifier, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err := e.sender.Send(ctx, n.Kind, n.Config, m)
	if err != nil {
		e.execLogged(context.Background(), `UPDATE notifiers SET last_error = ? WHERE id = ?`, truncate(err.Error(), 300), n.ID)
		e.log.Warn("notification failed", "channel", n.Name, "err", err)
		return err
	}
	e.execLogged(context.Background(), `UPDATE notifiers SET last_error = '', last_sent_at = ? WHERE id = ?`, e.now().Unix(), n.ID)
	return nil
}

// notifyAll sends to every enabled channel in the background.
func (e *Engine) notifyAll(m Message) {
	list, err := e.notifiers(context.Background(), true)
	if err != nil {
		e.log.Error("load notifiers", "err", err)
		return
	}
	for _, n := range list {
		go func() { _ = e.deliver(context.Background(), n, m) }()
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Announce sends a one-off notice that belongs to no rule (malware found,
// for example) to every enabled channel.
func (e *Engine) Announce(rule, subject, severity, text string) {
	if e == nil {
		return
	}
	e.notifyAll(Message{Server: e.server, Rule: rule, Subject: subject, Severity: severity, State: "firing", Text: text, Time: e.now()})
}

// execLogged runs a status write whose failure must not stop the caller
// (the work it records is done) but must not vanish either: it is logged.
func (e *Engine) execLogged(ctx context.Context, query string, args ...any) {
	if _, err := e.db.ExecContext(ctx, query, args...); err != nil {
		e.log.Error("saving state", "query", firstWords(query), "err", err)
	}
}

// firstWords shortens a query for a log line.
func firstWords(q string) string {
	if len(q) > 60 {
		return q[:60] + "…"
	}
	return q
}
