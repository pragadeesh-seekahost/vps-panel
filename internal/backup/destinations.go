package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

type Destination struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Kind           string    `json:"kind"`
	Summary        string    `json:"summary"`
	CreatedAt      time.Time `json:"created_at"`
	LastCheckAt    time.Time `json:"last_check_at,omitzero"`
	LastCheckOK    bool      `json:"last_check_ok"`
	LastCheckError string    `json:"last_check_error,omitempty"`
	Plans          int       `json:"plans"`
}

// DestinationInput is a new destination as the owner typed it.
type DestinationInput struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	// Password opens an existing repository; empty creates a new one with a
	// generated password.
	Password string `json:"password"`
}

// CreatedDestination is returned once, with the repository password.
type CreatedDestination struct {
	Destination Destination `json:"destination"`
	Password    string      `json:"password"`
	Created     bool        `json:"created"` // false: an existing repository was connected
}

var nameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._()-]{0,59}$`)

func destAAD(id int64) []byte { return []byte("backup-destination:" + strconv.FormatInt(id, 10)) }

func summarize(r agentproto.BackupRepo) string {
	switch r.Kind {
	case "local":
		return r.Path + " (this server)"
	case "s3":
		s := r.Endpoint + "/" + r.Bucket
		if p := strings.Trim(r.Path, "/"); p != "" {
			s += "/" + p
		}
		return s
	case "sftp":
		port := ""
		if r.Port != 0 && r.Port != 22 {
			port = ":" + strconv.Itoa(r.Port)
		}
		return r.User + "@" + r.Host + port + ":" + r.Path
	}
	return ""
}

// generatePassword makes a 32-character repository password.
func generatePassword() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, 32)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}

// CreateDestination connects a destination: it creates the restic
// repository (or opens an existing one) before anything is saved.
func (svc *Service) CreateDestination(ctx context.Context, in DestinationInput) (CreatedDestination, error) {
	var res CreatedDestination
	in.Name = strings.TrimSpace(in.Name)
	if !nameRe.MatchString(in.Name) {
		return res, fault.Invalid("give the destination a name (up to 60 letters, digits and spaces)")
	}
	repo := agentproto.BackupRepo{
		Kind: in.Kind, Path: strings.TrimSpace(in.Path), Endpoint: strings.TrimSpace(in.Endpoint), Bucket: strings.TrimSpace(in.Bucket),
		Region: strings.TrimSpace(in.Region), AccessKey: strings.TrimSpace(in.AccessKey), SecretKey: in.SecretKey,
		Host: strings.TrimSpace(in.Host), Port: in.Port, User: strings.TrimSpace(in.User), Password: in.Password,
	}
	if repo.Kind == "s3" {
		// People paste URLs; restic wants the host.
		repo.Endpoint = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(repo.Endpoint, "https://"), "http://"), "/")
	}
	if repo.Password == "" {
		repo.Password = generatePassword()
	} else if len(repo.Password) < 16 {
		return res, fault.Invalid("the existing repository's password must have at least 16 characters")
	}
	var exists int
	if err := svc.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_destinations WHERE name = ?`, in.Name).Scan(&exists); err != nil {
		return res, err
	}
	if exists > 0 {
		return res, fault.Invalid("a destination with that name already exists")
	}
	var init agentproto.BackupInitResult
	if err := svc.agent.Call(ctx, agentproto.OpBackupInit, agentproto.BackupRepoParams{Repo: repo}, &init); err != nil {
		return res, err
	}
	plain, _ := json.Marshal(repo)
	now := svc.now().Unix()
	tx, err := svc.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `INSERT INTO backup_destinations (name, kind, summary, config_enc, created_at) VALUES (?, ?, ?, x'', ?)`,
		in.Name, repo.Kind, summarize(repo), now)
	if err != nil {
		return res, err
	}
	id, _ := r.LastInsertId()
	enc, err := svc.box.Seal(plain, destAAD(id))
	if err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE backup_destinations SET config_enc = ? WHERE id = ?`, enc, id); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	d, err := svc.Destination(ctx, id)
	return CreatedDestination{Destination: d, Password: repo.Password, Created: init.Created}, err
}

func (svc *Service) Destinations(ctx context.Context) ([]Destination, error) {
	rows, err := svc.db.QueryContext(ctx, `SELECT d.id, d.name, d.kind, d.summary, d.created_at, d.last_check_at, d.last_check_ok, d.last_check_error,
		(SELECT COUNT(*) FROM backup_plans p WHERE p.destination_id = d.id)
		FROM backup_destinations d ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Destination{}
	for rows.Next() {
		var d Destination
		var created, checked int64
		var ok int
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &d.Summary, &created, &checked, &ok, &d.LastCheckError, &d.Plans); err != nil {
			return nil, err
		}
		d.CreatedAt = time.Unix(created, 0).UTC()
		if checked > 0 {
			d.LastCheckAt = time.Unix(checked, 0).UTC()
		}
		d.LastCheckOK = ok == 1
		out = append(out, d)
	}
	return out, rows.Err()
}

func (svc *Service) Destination(ctx context.Context, id int64) (Destination, error) {
	list, err := svc.Destinations(ctx)
	if err != nil {
		return Destination{}, err
	}
	for _, d := range list {
		if d.ID == id {
			return d, nil
		}
	}
	return Destination{}, fault.ErrNotFound
}

// repo opens a destination's sealed configuration.
func (svc *Service) repo(ctx context.Context, id int64) (agentproto.BackupRepo, string, error) {
	var r agentproto.BackupRepo
	var enc []byte
	var name string
	err := svc.db.QueryRowContext(ctx, `SELECT name, config_enc FROM backup_destinations WHERE id = ?`, id).Scan(&name, &enc)
	if errors.Is(err, sql.ErrNoRows) {
		return r, "", fault.ErrNotFound
	}
	if err != nil {
		return r, "", err
	}
	plain, err := svc.box.Open(enc, destAAD(id))
	if err != nil {
		return r, "", fmt.Errorf("opening the destination's settings: %w", err)
	}
	return r, name, json.Unmarshal(plain, &r)
}

// Password returns a destination's repository password (for safekeeping).
func (svc *Service) Password(ctx context.Context, id int64) (string, error) {
	r, _, err := svc.repo(ctx, id)
	return r.Password, err
}

// DeleteDestination forgets a destination. The backups stored there stay.
func (svc *Service) DeleteDestination(ctx context.Context, id int64) error {
	d, err := svc.Destination(ctx, id)
	if err != nil {
		return err
	}
	if d.Plans > 0 {
		return fault.Invalid("plans still back up to this destination; delete or change them first")
	}
	_, err = svc.db.ExecContext(ctx, `DELETE FROM backup_destinations WHERE id = ?`, id)
	return err
}

// SSHKey is the public key an SFTP server must accept.
func (svc *Service) SSHKey(ctx context.Context) (string, error) {
	var res agentproto.BackupSSHKeyResult
	err := svc.agent.Call(ctx, agentproto.OpBackupSSHKey, nil, &res)
	return res.PublicKey, err
}
