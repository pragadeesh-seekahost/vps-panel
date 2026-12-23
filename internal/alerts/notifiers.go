package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/format"
)

type Notifier struct {
	ID         int64         `json:"id"`
	Kind       string        `json:"kind"`
	Name       string        `json:"name"`
	Config     ChannelConfig `json:"config"`
	Enabled    bool          `json:"enabled"`
	LastSentAt time.Time     `json:"last_sent_at,omitzero"`
	LastError  string        `json:"last_error,omitempty"`
}

func notifierAAD(id int64) []byte { return []byte("notifier:" + strconv.FormatInt(id, 10)) }

func (e *Engine) seal(id int64, c ChannelConfig) ([]byte, error) {
	b, _ := json.Marshal(c)
	return e.box.Seal(b, notifierAAD(id))
}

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

// SetNotifierEnabled switches a channel on or off: alerts are sent only to channels that are on, and
// a test still goes to one that is off.
func (e *Engine) SetNotifierEnabled(ctx context.Context, id int64, enabled bool) error {
	en := 0
	if enabled {
		en = 1
	}
	res, err := e.db.ExecContext(ctx, `UPDATE notifiers SET enabled = ? WHERE id = ?`, en, id)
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

func (e *Engine) Notifiers(ctx context.Context) ([]Notifier, error) {
	list, err := e.notifiers(ctx, false)
	for i := range list {
		list[i].Config = list[i].Config.Redacted()
	}
	return list, err
}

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

func (e *Engine) Announce(rule, subject, severity, text string) {
	if e == nil {
		return
	}
	e.notifyAll(Message{Server: e.server, Rule: rule, Subject: subject, Severity: severity, State: "firing", Text: text, Time: e.now()})
}
