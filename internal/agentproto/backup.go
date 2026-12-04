package agentproto

import (
	"time"
)

// BackupRepo says where a restic repository is and how to open it.
type BackupRepo struct {
	Kind      string `json:"kind"`                 // local, s3, sftp
	Path      string `json:"path,omitempty"`       // local folder, or folder on the SFTP server, or prefix inside the bucket
	Endpoint  string `json:"endpoint,omitempty"`   // s3: host[:port], e.g. s3.eu-central-1.amazonaws.com
	Bucket    string `json:"bucket,omitempty"`     // s3
	Region    string `json:"region,omitempty"`     // s3 (optional)
	AccessKey string `json:"access_key,omitempty"` // s3
	SecretKey string `json:"secret_key,omitempty"` // s3
	Host      string `json:"host,omitempty"`       // sftp
	Port      int    `json:"port,omitempty"`       // sftp (default 22)
	User      string `json:"user,omitempty"`       // sftp
	Password  string `json:"password"`             // the repository's encryption password
}

type BackupRepoParams struct {
	Repo BackupRepo `json:"repo"`
}

type BackupInitResult struct {
	Created bool `json:"created"` // false: an existing repository was opened
}

// BackupRunParams backs up one site (Slug set) or the panel's own
// configuration (System true) as one snapshot.
type BackupRunParams struct {
	Repo   BackupRepo `json:"repo"`
	Slug   string     `json:"slug,omitempty"`
	DBs    []string   `json:"dbs,omitempty"` // the site's databases to dump into the snapshot
	System bool       `json:"system,omitempty"`
	Tags   []string   `json:"tags,omitempty"` // extra tags, e.g. pre-restore
}

type BackupRunResult struct {
	SnapshotID string `json:"snapshot_id"`
	Files      int64  `json:"files"`
	Bytes      int64  `json:"bytes"` // total size of what was backed up
	Added      int64  `json:"added"` // new data stored in the repository
	Warnings   string `json:"warnings,omitempty"`
}

type BackupForgetParams struct {
	Repo        BackupRepo `json:"repo"`
	Tag         string     `json:"tag"` // site:<slug> or system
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
	ReadSubset int        `json:"read_subset"` // percent of the stored data to read back (0 = structure only)
}

type BackupSnapshotsParams struct {
	Repo BackupRepo `json:"repo"`
	Tag  string     `json:"tag,omitempty"` // only snapshots with this tag
}

type BackupSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Tags  []string  `json:"tags"`
	Files int64     `json:"files"`
	Bytes int64     `json:"bytes"`
	Added int64     `json:"added"`
	// Stored is the space the snapshot added to the repository after
	// compression (0 when restic did not record it).
	Stored int64 `json:"stored,omitempty"`
}

type BackupSnapshotsResult struct {
	Snapshots []BackupSnapshot `json:"snapshots"`
}

// BackupLsParams lists one folder of a site's public folder in a snapshot.
type BackupLsParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Path     string     `json:"path"` // inside public/, "" for public itself
}

type BackupEntry struct {
	Name  string    `json:"name"`
	Type  string    `json:"type"` // file, dir, symlink
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
}

type BackupLsResult struct {
	Entries   []BackupEntry `json:"entries"`
	Databases []string      `json:"databases"` // database dumps in the snapshot
}

// BackupRestoreParams restores into the site the snapshot was taken of.
type BackupRestoreParams struct {
	Repo     BackupRepo `json:"repo"`
	Snapshot string     `json:"snapshot"`
	Slug     string     `json:"slug"`
	Files    bool       `json:"files"`           // restore website files
	Paths    []string   `json:"paths,omitempty"` // only these, inside public/ (empty: the whole folder)
	DBs      []string   `json:"dbs,omitempty"`   // databases to restore
}

type BackupRestoreResult struct {
	Files int      `json:"files"` // paths put back
	DBs   []string `json:"dbs"`
	// Warning reports something that went wrong after the data was put
	// back (the app did not restart).
	Warning string `json:"warning,omitempty"`
}

type BackupSSHKeyResult struct {
	PublicKey string `json:"public_key"`
}
