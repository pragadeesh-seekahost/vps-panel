// Package audit keeps the hash-chained record of who did what, when and from where.
package audit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/store"
)

const genesis = "0000000000000000000000000000000000000000000000000000000000000000"

const anchorKey = "audit.anchor"

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func start(ctx context.Context, q querier) (string, error) {
	h := genesis
	err := q.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, anchorKey).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return genesis, nil
	}
	return h, err
}

type Entry struct {
	ID        int64             `json:"id"`
	Time      time.Time         `json:"time"`
	ActorID   int64             `json:"actor_id,omitempty"`
	Actor     string            `json:"actor"`
	IP        string            `json:"ip"`
	UserAgent string            `json:"user_agent"`
	Action    string            `json:"action"`
	Target    string            `json:"target"`
	Details   map[string]string `json:"details,omitempty"`
	Result    string            `json:"result"`
	Label     string            `json:"label,omitempty"`
	PrevHash  string            `json:"prev_hash"`
	Hash      string            `json:"hash"`
}

const (
	ResultOK     = "ok"
	ResultFailed = "failed"
)

type Log struct {
	db     *store.DB
	log    *slog.Logger
	mirror string
	mu     sync.Mutex
	now    func() time.Time
}

func New(db *store.DB, log *slog.Logger, mirrorPath string) *Log {
	return &Log{db: db, log: log, mirror: mirrorPath, now: time.Now}
}

func (l *Log) Record(ctx context.Context, e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.Time = l.now().UTC().Truncate(time.Second)
	if e.Details == nil {
		e.Details = map[string]string{}
	}
	err := l.db.Tx(ctx, func(tx *sql.Tx) error {
		var prev string
		err := tx.QueryRowContext(ctx, `SELECT hash FROM audit_log ORDER BY id DESC LIMIT 1`).Scan(&prev)
		if errors.Is(err, sql.ErrNoRows) {
			prev, err = start(ctx, tx)
		}
		if err != nil {
			return err
		}
		e.PrevHash = prev
		e.Hash = chainHash(e)
		details, _ := json.Marshal(e.Details)
		var actorID any
		if e.ActorID != 0 {
			actorID = e.ActorID
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO audit_log
			(ts, actor_id, actor, ip, user_agent, action, target, details, result, prev_hash, hash)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.Time.Unix(), actorID, e.Actor, e.IP, e.UserAgent, e.Action, e.Target, string(details), e.Result, e.PrevHash, e.Hash)
		if err != nil {
			return err
		}
		e.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	l.writeMirror(e)
	return nil
}

func (l *Log) MustRecord(ctx context.Context, e Entry) {
	if err := l.Record(ctx, e); err != nil {
		l.log.Error("audit record failed", "action", e.Action, "err", err)
	}
}

func (l *Log) writeMirror(e Entry) {
	if l.mirror == "" {
		return
	}
	f, err := os.OpenFile(l.mirror, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		l.log.Warn("audit mirror", "err", err)
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(e)
}

func chainHash(e Entry) string {
	canon, _ := json.Marshal(struct {
		Time      int64             `json:"t"`
		ActorID   int64             `json:"aid"`
		Actor     string            `json:"a"`
		IP        string            `json:"ip"`
		UserAgent string            `json:"ua"`
		Action    string            `json:"act"`
		Target    string            `json:"tgt"`
		Details   map[string]string `json:"d"`
		Result    string            `json:"r"`
	}{e.Time.Unix(), e.ActorID, e.Actor, e.IP, e.UserAgent, e.Action, e.Target, e.Details, e.Result})
	h := sha256.New()
	h.Write([]byte(e.PrevHash))
	h.Write([]byte{'\n'})
	h.Write(canon)
	return hex.EncodeToString(h.Sum(nil))
}

func (l *Log) List(ctx context.Context, beforeID int64, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, ts, COALESCE(actor_id, 0), actor, ip, user_agent, action, target, details, result, prev_hash, hash
		FROM audit_log`
	args := []any{}
	if beforeID > 0 {
		q += ` WHERE id < ?`
		args = append(args, beforeID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := l.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		e.Label = Label(e.Action)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (l *Log) LastServiceActions(ctx context.Context) (map[string]Entry, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT id, ts, COALESCE(actor_id, 0), actor, ip, user_agent, action, target, details, result, prev_hash, hash
		FROM audit_log WHERE id IN (
			SELECT MAX(id) FROM audit_log
			WHERE action IN ('service.start', 'service.stop', 'service.restart', 'service.reload') AND result = ?
			GROUP BY target)`, ResultOK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Entry{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out[e.Target] = e
	}
	return out, rows.Err()
}

type VerifyResult struct {
	OK        bool  `json:"ok"`
	Entries   int   `json:"entries"`
	BrokenAt  int64 `json:"broken_at,omitempty"`
	CheckedAt int64 `json:"checked_at"`
}

func (l *Log) Verify(ctx context.Context) (VerifyResult, error) {
	res := VerifyResult{OK: true, CheckedAt: l.now().Unix()}
	prev, err := start(ctx, l.db)
	if err != nil {
		return res, err
	}
	rows, err := l.db.QueryContext(ctx, `SELECT id, ts, COALESCE(actor_id, 0), actor, ip, user_agent, action, target, details, result, prev_hash, hash
		FROM audit_log ORDER BY id`)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return res, err
		}
		res.Entries++
		if e.PrevHash != prev || chainHash(e) != e.Hash {
			res.OK, res.BrokenAt = false, e.ID
			return res, nil
		}
		prev = e.Hash
	}
	return res, rows.Err()
}

func (l *Log) Prune(ctx context.Context, cutoff time.Time) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var n int64
	err := l.db.Tx(ctx, func(tx *sql.Tx) error {
		var last int64
		var hash string
		err := tx.QueryRowContext(ctx, `SELECT id, hash FROM audit_log WHERE ts < ? ORDER BY id DESC LIMIT 1`, cutoff.Unix()).Scan(&last, &hash)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM audit_log WHERE id <= ?`, last)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		_, err = tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, anchorKey, hash)
		return err
	})
	return n, err
}

type scanner interface{ Scan(...any) error }

func scan(s scanner) (Entry, error) {
	var e Entry
	var ts int64
	var details string
	if err := s.Scan(&e.ID, &ts, &e.ActorID, &e.Actor, &e.IP, &e.UserAgent, &e.Action, &e.Target, &details, &e.Result, &e.PrevHash, &e.Hash); err != nil {
		return e, err
	}
	e.Time = time.Unix(ts, 0).UTC()
	if err := json.Unmarshal([]byte(details), &e.Details); err != nil {
		return e, err
	}
	return e, nil
}
