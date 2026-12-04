package agent

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/atomicfile"
)

// ensureRestic installs the pinned restic if it is missing.
func (b *BackupOps) ensureRestic(ctx context.Context) (string, error) {
	if b.Restic != "" {
		return b.Restic, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.Stack.path(resticPath())
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o022 == 0 {
		return p, nil
	}
	sum, ok := ResticSHA256[runtime.GOARCH]
	if !ok {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "backups are not available on " + runtime.GOARCH}
	}
	body, err := b.Stack.fetch(ctx, resticURL(runtime.GOARCH), resticMaxSize)
	if err != nil {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "downloading restic failed: " + err.Error()}
	}
	got := sha256.Sum256(body)
	if hex.EncodeToString(got[:]) != sum {
		return "", &agentproto.Error{Code: agentproto.CodeInternal, Message: "the downloaded restic did not match its published checksum, so it was not used"}
	}
	bin, err := io.ReadAll(io.LimitReader(bzip2.NewReader(bytes.NewReader(body)), resticMaxSize*2))
	if err != nil {
		return "", fmt.Errorf("unpacking restic: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := atomicfile.Write(p, bin, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// repoArgs turns a destination into restic's repository argument, options
// and environment. Secrets travel only in the environment of the restic
// process (readable by root alone).
func (b *BackupOps) repoArgs(r agentproto.BackupRepo) (repo string, opts []string, env []string) {
	env = []string{"RESTIC_PASSWORD=" + r.Password}
	switch r.Kind {
	case "local":
		repo = b.Stack.path(r.Path)
	case "s3":
		repo = "s3:https://" + r.Endpoint + "/" + r.Bucket
		if p := strings.Trim(r.Path, "/"); p != "" {
			repo += "/" + p
		}
		env = append(env, "AWS_ACCESS_KEY_ID="+r.AccessKey, "AWS_SECRET_ACCESS_KEY="+r.SecretKey)
		if r.Region != "" {
			env = append(env, "AWS_DEFAULT_REGION="+r.Region)
		}
	case "sftp":
		port := r.Port
		if port == 0 {
			port = 22
		}
		host := r.Host
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		// sftp://user@host:port/relative or sftp://user@host:port//absolute
		repo = fmt.Sprintf("sftp://%s@%s:%d/%s", r.User, host, port, r.Path)
		opts = append(opts, "-o", "sftp.args=-i "+b.Stack.path(backupKey)+" -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="+b.Stack.path(backupHosts)+" -o ServerAliveInterval=30")
	}
	return repo, opts, env
}

type resticRun struct {
	stdout []byte
	stderr []byte
	code   int
}

// lockArgs chooses how a command deals with repository locks. A check
// or prune holds an exclusive lock for minutes: listing does not need a
// lock at all, and writing commands wait for it instead of failing.
func lockArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	switch args[0] {
	case "snapshots", "ls", "cat":
		return []string{"--no-lock"}
	case "backup", "restore", "forget", "prune", "check":
		return []string{"--retry-lock", "10m"}
	}
	return nil
}

// exclusive reports whether a restic command needs the repository to
// itself.
func exclusive(args []string) bool {
	return len(args) > 0 && (args[0] == "prune" || args[0] == "check" || (args[0] == "forget" && slices.Contains(args, "--prune")))
}

// restic runs one restic command against r.
func (b *BackupOps) restic(ctx context.Context, r agentproto.BackupRepo, stdout io.Writer, args ...string) (resticRun, error) {
	bin, err := b.ensureRestic(ctx)
	if err != nil {
		return resticRun{}, err
	}
	if exclusive(args) {
		// A backup cut off by a crash, a kill or a power loss leaves its
		// lock behind, and every prune and check after it would wait and
		// then fail ("repository is already locked") until someone ran
		// `restic unlock` by hand. Plain unlock removes only stale locks
		// (a process of this server that no longer runs, or older than 30
		// minutes); a running backup keeps its lock. If unlocking fails, the
		// command that follows reports the lock itself.
		_, _ = b.restic(ctx, r, nil, "unlock")
	}
	repo, opts, env := b.repoArgs(r)
	cache := b.Stack.path(resticCache)
	_ = os.MkdirAll(cache, 0o700)
	full := append(append([]string{"--repo", repo, "--cache-dir", cache}, opts...), lockArgs(args)...)
	full = append(full, args...)
	var out bytes.Buffer
	if stdout == nil {
		stdout = &out
	}
	env = append(env, "PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C.UTF-8")
	stderr, err := runProc(ctx, Proc{Name: bin, Args: full, Stdout: stdout, UID: -1, Env: env, Dir: "/", Low: true})
	res := resticRun{stdout: out.Bytes(), stderr: stderr}
	var ee interface{ ExitCode() int }
	if errors.As(err, &ee) {
		res.code = ee.ExitCode()
	}
	return res, err
}

// resticError turns restic's message into one for the panel.
func resticError(what string, run resticRun, err error) error {
	msg := strings.TrimSpace(string(run.stderr))
	// Keep the last meaningful lines; restic prints its own explanation last.
	if lines := strings.Split(msg, "\n"); len(lines) > 6 {
		msg = strings.Join(lines[len(lines)-6:], "\n")
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	switch {
	case strings.Contains(msg, "wrong password"):
		msg = "the repository password is wrong"
	case strings.Contains(msg, "Is there a repository at the following location?"), strings.Contains(msg, "repository does not exist"):
		msg = "there is no backup repository at this destination"
	case strings.Contains(msg, "Permission denied (publickey"):
		msg = "the SFTP server refused the panel's key; add the public key shown in the panel to the server's authorized_keys"
	}
	return &agentproto.Error{Code: agentproto.CodeInternal, Message: what + ": " + msg}
}

// resticSummary is the last line of `restic backup --json`.
type resticSummary struct {
	MessageType string `json:"message_type"`
	SnapshotID  string `json:"snapshot_id"`
	DataAdded   int64  `json:"data_added"`
	TotalFiles  int64  `json:"total_files_processed"`
	TotalBytes  int64  `json:"total_bytes_processed"`
	Error       *struct {
		Message string `json:"message"`
	} `json:"error"`
	Item string `json:"item"`
}

// ParseBackupJSON reads restic's JSON progress and returns the summary and
// the per-file errors it reported.
func ParseBackupJSON(out []byte) (resticSummary, []string) {
	var sum resticSummary
	var warns []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var m resticSummary
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch m.MessageType {
		case "summary":
			sum = m
		case "error":
			if m.Error != nil && len(warns) < 20 {
				warns = append(warns, strings.TrimSpace(m.Item+": "+m.Error.Message))
			}
		}
	}
	return sum, warns
}

type resticSnapshot struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Tags    []string  `json:"tags"`
	Summary *struct {
		TotalFiles int64 `json:"total_files_processed"`
		TotalBytes int64 `json:"total_bytes_processed"`
		DataAdded  int64 `json:"data_added"`
		Packed     int64 `json:"data_added_packed"`
	} `json:"summary"`
}

func (b *BackupOps) snapshots(ctx context.Context, r agentproto.BackupRepo, filter ...string) ([]agentproto.BackupSnapshot, error) {
	var out bytes.Buffer
	run, err := b.restic(ctx, r, &out, append([]string{"snapshots", "--json"}, filter...)...)
	if err != nil {
		return nil, resticError("listing snapshots", run, err)
	}
	var raw []resticSnapshot
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("reading the snapshot list: %w", err)
	}
	list := make([]agentproto.BackupSnapshot, 0, len(raw))
	for _, s := range raw {
		snap := agentproto.BackupSnapshot{ID: s.ID, Time: s.Time.UTC(), Tags: s.Tags}
		if snap.Tags == nil {
			snap.Tags = []string{}
		}
		if s.Summary != nil {
			snap.Files, snap.Bytes, snap.Added, snap.Stored = s.Summary.TotalFiles, s.Summary.TotalBytes, s.Summary.DataAdded, s.Summary.Packed
		}
		list = append(list, snap)
	}
	slices.SortFunc(list, func(a, b agentproto.BackupSnapshot) int { return b.Time.Compare(a.Time) })
	return list, nil
}

// siteSnapshot finds a snapshot and refuses it unless it was taken of slug.
func (b *BackupOps) siteSnapshot(ctx context.Context, r agentproto.BackupRepo, id, slug string) (agentproto.BackupSnapshot, error) {
	list, err := b.snapshots(ctx, r, "--tag", "site:"+slug)
	if err != nil {
		return agentproto.BackupSnapshot{}, err
	}
	for _, s := range list {
		if strings.HasPrefix(s.ID, id) {
			return s, nil
		}
	}
	return agentproto.BackupSnapshot{}, &agentproto.Error{Code: agentproto.CodeNotFound, Message: "that snapshot does not exist or belongs to another site"}
}

type resticNode struct {
	StructType string    `json:"struct_type"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	MTime      time.Time `json:"mtime"`
}
