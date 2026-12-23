package agentproto

import (
	"time"
)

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
	Size   int64  `json:"size,omitempty"`
}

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
	Bytes int64 `json:"bytes"`
}

type PMAStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	Latest    string `json:"latest"`
	PHP       string `json:"php,omitempty"`
	Socket    string `json:"socket,omitempty"`
	Root      string `json:"root,omitempty"`
	Problem   string `json:"problem,omitempty"`
	// Blocked says why phpMyAdmin cannot be set up on this server yet.
	Blocked string `json:"blocked,omitempty"`
}

type PMALoginParams struct {
	Slug    string `json:"slug"`
	Minutes int    `json:"minutes"`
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
