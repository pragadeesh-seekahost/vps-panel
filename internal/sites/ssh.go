package sites

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sshkeys"
)

// MaxSSHKeys bounds the keys of one site.
const MaxSSHKeys = 50

type SSHKey struct {
	ID          int64     `json:"id"`
	Label       string    `json:"label"`
	Type        string    `json:"type"`
	Fingerprint string    `json:"fingerprint"`
	Comment     string    `json:"comment"`
	CreatedAt   time.Time `json:"created_at"`
}

type SSHAccess struct {
	Mode        string   `json:"mode"`
	PasswordOn  bool     `json:"password_enabled"`
	Keys        []SSHKey `json:"keys"`
	User        string   `json:"user"`
	Port        int      `json:"port"`
	Installed   bool     `json:"installed"`
	StartFolder string   `json:"start_folder"`
}

func (svc *Service) sshKeys(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, siteID int64) ([]SSHKey, []string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, label, public_key, fingerprint, created_at FROM ssh_keys WHERE site_id = ? ORDER BY id`, siteID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	keys := []SSHKey{}
	var lines []string
	for rows.Next() {
		var k SSHKey
		var line string
		var created int64
		if err := rows.Scan(&k.ID, &k.Label, &line, &k.Fingerprint, &created); err != nil {
			return nil, nil, err
		}
		if parsed, err := sshkeys.Parse(line); err == nil {
			k.Type, k.Comment = parsed.Type, parsed.Comment
		}
		k.CreatedAt = time.Unix(created, 0).UTC()
		keys = append(keys, k)
		lines = append(lines, line)
	}
	return keys, lines, rows.Err()
}

// SSH returns the site's login settings.
func (svc *Service) SSH(ctx context.Context, site Site) (SSHAccess, error) {
	keys, _, err := svc.sshKeys(ctx, svc.db, site.ID)
	if err != nil {
		return SSHAccess{}, err
	}
	var info agentproto.SSHInfo
	if err := svc.agent.Call(ctx, agentproto.OpSSHInfo, nil, &info); err != nil {
		return SSHAccess{}, err
	}
	start := "/public"
	if site.SSHMode == "shell" {
		start = site.DocRoot
	}
	return SSHAccess{Mode: site.SSHMode, PasswordOn: site.SSHPassword, Keys: keys, User: site.SystemUser, Port: info.Port, Installed: info.Installed, StartFolder: start}, nil
}

// applySSH pushes the stored settings to the server inside tx; password,
// when set, becomes the user's new password.
func (svc *Service) applySSH(ctx context.Context, tx *sql.Tx, site Site, password string) error {
	var mode string
	var pw int
	if err := tx.QueryRowContext(ctx, `SELECT ssh_mode, ssh_password FROM sites WHERE id = ?`, site.ID).Scan(&mode, &pw); err != nil {
		return err
	}
	_, lines, err := svc.sshKeys(ctx, tx, site.ID)
	if err != nil {
		return err
	}
	if lines == nil {
		lines = []string{}
	}
	return svc.agent.Call(ctx, agentproto.OpSSHApply, agentproto.SSHApplyParams{
		Slug: site.Slug, Mode: mode, Keys: lines, Password: password, PasswordAuth: pw != 0,
	}, nil)
}

type SSHSettings struct {
	Mode          string `json:"mode"`
	PasswordOn    bool   `json:"password_enabled"`
	ResetPassword bool   `json:"reset_password"`
}

// UpdateSSH changes the login mode and password setting. A new password is
// generated (and returned once) when password logins are switched on or a
// reset is asked for.
func (svc *Service) UpdateSSH(ctx context.Context, site Site, s SSHSettings) (string, error) {
	switch s.Mode {
	case "none", "sftp", "shell":
	default:
		return "", fault.Invalid("choose no access, SFTP only or SSH shell")
	}
	if s.Mode == "none" {
		s.PasswordOn = false
	}
	password := ""
	if s.PasswordOn && (!site.SSHPassword || s.ResetPassword) {
		password = GeneratePassword()
	}
	err := svc.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE sites SET ssh_mode = ?, ssh_password = ? WHERE id = ?`, s.Mode, s.PasswordOn, site.ID); err != nil {
			return err
		}
		return svc.applySSH(ctx, tx, site, password)
	})
	return password, err
}

func (svc *Service) AddSSHKey(ctx context.Context, site Site, label, text string) (SSHKey, error) {
	key, err := sshkeys.Parse(text)
	if err != nil {
		return SSHKey{}, fault.Invalid(err.Error())
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = key.Comment
	}
	if label == "" {
		label = strings.TrimPrefix(key.Type, "ssh-") + " key"
	}
	if len(label) > 100 {
		label = label[:100]
	}
	var id int64
	err = svc.db.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ssh_keys WHERE site_id = ?`, site.ID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxSSHKeys {
			return fault.Invalid("a site can have at most 50 keys")
		}
		var dup int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ssh_keys WHERE site_id = ? AND fingerprint = ?`, site.ID, key.Fingerprint).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return fault.Invalid("this key is already added")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO ssh_keys (site_id, label, public_key, fingerprint, created_at) VALUES (?, ?, ?, ?, ?)`,
			site.ID, label, key.Line, key.Fingerprint, svc.now().Unix())
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return svc.applySSH(ctx, tx, site, "")
	})
	return SSHKey{ID: id, Label: label, Type: key.Type, Fingerprint: key.Fingerprint, Comment: key.Comment, CreatedAt: svc.now().UTC()}, err
}

func (svc *Service) DeleteSSHKey(ctx context.Context, site Site, id int64) error {
	return svc.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM ssh_keys WHERE id = ? AND site_id = ?`, id, site.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fault.ErrNotFound
		}
		return svc.applySSH(ctx, tx, site, "")
	})
}
