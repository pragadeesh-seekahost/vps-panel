package agentproto

import (
	"time"
)

type BackupRepo struct {
	Kind      string `json:"kind"`
	Path      string `json:"path,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Region    string `json:"region,omitempty"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	User      string `json:"user,omitempty"`
	Password  string `json:"password"`
}

type BackupRepoParams struct {
	Repo BackupRepo `json:"repo"`
}

// BackupStatsResult is what a repository takes up at its destination, compressed and without
// duplicates, and how many snapshots it holds.
type BackupStatsResult struct {
	Bytes     int64 `json:"bytes"`
	Snapshots int   `json:"snapshots"`
}

// BackupInitParams sets up a destination: a new repository there, or, with Connect, the one that
// already holds the panel's backups.
type BackupInitParams struct {
	Repo    BackupRepo `json:"repo"`
	Connect bool       `json:"connect,omitempty"`
}

type BackupRunParams struct {
	Repo   BackupRepo `json:"repo"`
	Slug   string     `json:"slug,omitempty"`
	DBs    []string   `json:"dbs,omitempty"`
	System bool       `json:"system,omitempty"`
	Tags   []string   `json:"tags,omitempty"`
}

type BackupRunResult struct {
	SnapshotID string `json:"snapshot_id"`
	Files      int64  `json:"files"`
	Bytes      int64  `json:"bytes"`
	Added      int64  `json:"added"`
	Warnings   string `json:"warnings,omitempty"`
}

type BackupForgetParams struct {
	Repo        BackupRepo `json:"repo"`
	Tag         string     `json:"tag"`
	KeepLast    int        `json:"keep_last,omitempty"`
	KeepDaily   int        `json:"keep_daily,omitempty"`
	KeepWeekly  int        `json:"keep_weekly,omitempty"`
	KeepMonthly int        `json:"keep_monthly,omitempty"`
	Prune       bool       `json:"prune,omitempty"`
}

type BackupForgetResult struct {
	Removed int `json:"removed"`
}

type BackupCheckParams struct {
	Repo       BackupRepo `json:"repo"`
	ReadSubset int        `json:"read_subset"`
}

type BackupSnapshotsParams struct {
	Repo BackupRepo `json:"repo"`
	Tag  string     `json:"tag,omitempty"`
}

type BackupSnapshot struct {
	ID     string    `json:"id"`
	Time   time.Time `json:"time"`
	Tags   []string  `json:"tags"`
	Files  int64     `json:"files"`
	Bytes  int64     `json:"bytes"`
	Added  int64     `json:"added"`
	Stored int64     `json:"stored,omitempty"`
}

type BackupSnapshotsResult struct {
	Snapshots []BackupSnapshot `json:"snapshots"`
}

type BackupLsParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Path     string     `json:"path"`
}

type BackupEntry struct {
	Name  string    `json:"name"`
	Type  string    `json:"type"`
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

type BackupLsResult struct {
	Entries   []BackupEntry `json:"entries"`
	Databases []string      `json:"databases"`
}

type BackupRestoreParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Files    bool       `json:"files"`
	Paths    []string   `json:"paths,omitempty"`
	DBs      []string   `json:"dbs,omitempty"`
}

type BackupRestoreResult struct {
	Files   int      `json:"files"`
	DBs     []string `json:"dbs"`
	Warning string   `json:"warning,omitempty"`
}

type BackupSSHKeyResult struct {
	PublicKey string `json:"public_key"`
}
