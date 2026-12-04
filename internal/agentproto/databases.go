package agentproto

import (
	"time"
)

// DB engines: MariaDB ("", the default) and PostgreSQL.
const (
	EngineMariaDB  = ""
	EnginePostgres = "postgres"
)

type DBSiteParams struct {
	Slug   string `json:"slug"`
	Engine string `json:"engine,omitempty"`
}

type DBNameParams struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Engine string `json:"engine,omitempty"`
	// Size is an import's size when the panel knows it (checked against free space).
	Size int64 `json:"size,omitempty"`
}

// DBUserApplyParams creates or updates a database user. An empty Password
// keeps the current one (it is required for a new user). DBs lists every
// database of the site the user may use; access to others is removed.
type DBUserApplyParams struct {
	Engine   string   `json:"engine,omitempty"`
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	Password string   `json:"password,omitempty"`
	DBs      []string `json:"dbs"`
}

type DBInfo struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Tables int    `json:"tables"`
}

type DBUser struct {
	Name string   `json:"name"`
	DBs  []string `json:"dbs"`
}

type DBListResult struct {
	Installed bool     `json:"installed"`
	Running   bool     `json:"running"`
	Version   string   `json:"version,omitempty"`
	DBs       []DBInfo `json:"dbs"`
	Users     []DBUser `json:"users"`
}

type DBImportResult struct {
	Bytes int64 `json:"bytes"` // uncompressed SQL read
}

// PMAStatus describes the panel's phpMyAdmin.
type PMAStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"` // installed release
	Latest    string `json:"latest"`            // the release this agent installs
	PHP       string `json:"php,omitempty"`     // PHP version of its pool
	// Socket is the PHP-FPM socket (only the panel's user may connect),
	// Root the directory served under /pma/.
	Socket string `json:"socket,omitempty"`
	Root   string `json:"root,omitempty"`
	// Problem says why it is not usable although installed (e.g. its PHP
	// version was removed); installing again repairs it.
	Problem string `json:"problem,omitempty"`
}

type PMALoginParams struct {
	Slug    string `json:"slug"`
	Minutes int    `json:"minutes"` // lifetime, 5-720
}

type PMALoginResult struct {
	User     string    `json:"user"`
	Password string    `json:"password"`
	Expires  time.Time `json:"expires"`
}

type PMALogoutParams struct {
	User string `json:"user"`
}

type PMASweepResult struct {
	Dropped int `json:"dropped"`
}
