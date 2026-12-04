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
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
	"github.com/pragadeesh-seekahost/vps-panel/internal/metrics"
	"github.com/pragadeesh-seekahost/vps-panel/internal/schedule"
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

// Tasks evaluate the rules every EvalInterval.
func (e *Engine) Tasks() []schedule.Task {
	return []schedule.Task{{Name: "evaluate alerts", First: EvalInterval, Every: EvalInterval, Run: e.Evaluate}}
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
	ev := &evaluation{e: e, firing: firing, sample: e.latest(), now: e.now()}
	for _, r := range rules {
		if !r.Enabled {
			e.clearPending(r.ID)
			continue
		}
		obs, fresh := ev.observe(ctx, r)
		if !fresh {
			continue
		}
		if err := ev.apply(ctx, r, obs); err != nil {
			return err
		}
	}
	return nil
}

// evaluation is one pass over the rules.
type evaluation struct {
	e            *Engine
	firing       map[string]Event
	sample       metrics.Sample
	now          time.Time
	services     []agentproto.ServiceStatus
	servicesRead bool
}

// observe reads what a rule watches; without fresh data a rule neither
// fires nor resolves.
func (ev *evaluation) observe(ctx context.Context, r Rule) ([]observation, bool) {
	switch r.Kind {
	case "metric":
		if ev.sample.Time.IsZero() || ev.now.Sub(ev.sample.Time) > 2*time.Minute {
			return nil, false
		}
		return metricObservations(r, ev.sample), true
	case "service":
		if !ev.servicesRead {
			if ev.e.services == nil {
				return nil, false
			}
			services, err := ev.e.services(ctx)
			if err != nil {
				ev.e.log.Warn("alerts: list services", "err", err)
				return nil, false
			}
			ev.services, ev.servicesRead = services, true
		}
		return serviceObservations(ev.services), true
	}
	return nil, true
}

func (ev *evaluation) apply(ctx context.Context, r Rule, obs []observation) error {
	seen := map[string]bool{}
	for _, o := range obs {
		seen[o.subject] = true
		if err := ev.update(ctx, r, o); err != nil {
			return err
		}
	}
	// A subject that disappeared (unmounted disk, removed service) resolves.
	for key, fe := range ev.firing {
		if fe.RuleID == r.ID && !seen[fe.Subject] && strings.HasPrefix(key, strconv.FormatInt(r.ID, 10)+":") {
			if err := ev.e.resolve(ctx, r, fe, observation{subject: fe.Subject, text: "no longer present"}, ev.now); err != nil {
				return err
			}
		}
	}
	return nil
}

// update fires a subject once it has been active for the rule's time, and
// resolves it once it is clear.
func (ev *evaluation) update(ctx context.Context, r Rule, o observation) error {
	key := pendingKey(r.ID, o.subject)
	fe, isFiring := ev.firing[key]
	switch {
	case o.active && !isFiring:
		if ev.now.Sub(ev.e.pendingSince(key, ev.now)) >= time.Duration(r.ForSeconds)*time.Second {
			return ev.e.fire(ctx, r, o, ev.now)
		}
	case !o.active:
		ev.e.mu.Lock()
		delete(ev.e.pending, key)
		ev.e.mu.Unlock()
		if isFiring && o.clear {
			return ev.e.resolve(ctx, r, fe, o, ev.now)
		}
	}
	return nil
}

func (e *Engine) pendingSince(key string, now time.Time) time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	since, ok := e.pending[key]
	if !ok {
		since = now
		e.pending[key] = now
	}
	return since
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

// UpdateRule changes a rule's switch, threshold and duration.
func (e *Engine) UpdateRule(ctx context.Context, id int64, enabled bool, threshold float64, forSeconds int) (Rule, error) {
	if forSeconds < 0 || forSeconds > 86400 {
		return Rule{}, fault.Invalid("duration must be between 0 seconds and 24 hours")
	}
	var kind string
	if err := e.db.QueryRowContext(ctx, `SELECT kind FROM alert_rules WHERE id = ?`, id).Scan(&kind); errors.Is(err, sql.ErrNoRows) {
		return Rule{}, fault.ErrNotFound
	} else if err != nil {
		return Rule{}, err
	}
	if kind == "metric" && (threshold < 1 || threshold > 100) {
		return Rule{}, fault.Invalid("threshold must be between 1 and 100 percent")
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
	return Rule{}, fault.ErrNotFound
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
		return Notifier{}, fault.Invalid("give the channel a name of up to 60 characters")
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
		return fault.ErrNotFound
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
	return fault.ErrNotFound
}

func (e *Engine) deliver(ctx context.Context, n Notifier, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err := e.sender.Send(ctx, n.Kind, n.Config, m)
	if err != nil {
		e.db.ExecLogged(context.Background(), e.log, `UPDATE notifiers SET last_error = ? WHERE id = ?`, format.Truncate(err.Error(), 300), n.ID)
		e.log.Warn("notification failed", "channel", n.Name, "err", err)
		return err
	}
	e.db.ExecLogged(context.Background(), e.log, `UPDATE notifiers SET last_error = '', last_sent_at = ? WHERE id = ?`, e.now().Unix(), n.ID)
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

// Announce sends a one-off notice that belongs to no rule (malware found,
// for example) to every enabled channel.
func (e *Engine) Announce(rule, subject, severity, text string) {
	if e == nil {
		return
	}
	e.notifyAll(Message{Server: e.server, Rule: rule, Subject: subject, Severity: severity, State: "firing", Text: text, Time: e.now()})
}
