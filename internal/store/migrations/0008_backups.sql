-- Phase 7: backup destinations, plans and runs.

-- A restic repository. config_enc holds the full destination, including
-- its access keys and the repository's encryption password, sealed with
-- secret.key; summary says where it is, without secrets.
CREATE TABLE backup_destinations (
    id               INTEGER PRIMARY KEY,
    name             TEXT    NOT NULL UNIQUE,
    kind             TEXT    NOT NULL CHECK (kind IN ('local', 's3', 'sftp')),
    summary          TEXT    NOT NULL,
    config_enc       BLOB    NOT NULL,
    created_at       INTEGER NOT NULL,
    last_check_at    INTEGER NOT NULL DEFAULT 0,
    last_check_ok    INTEGER NOT NULL DEFAULT 0,
    last_check_error TEXT    NOT NULL DEFAULT '',
    last_prune_at    INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE backup_plans (
    id             INTEGER PRIMARY KEY,
    name           TEXT    NOT NULL,
    destination_id INTEGER NOT NULL REFERENCES backup_destinations (id) ON DELETE RESTRICT,
    all_sites      INTEGER NOT NULL DEFAULT 1,
    site_ids       TEXT    NOT NULL DEFAULT '[]', -- JSON, when all_sites = 0
    include_system INTEGER NOT NULL DEFAULT 1,
    frequency      TEXT    NOT NULL CHECK (frequency IN ('daily', 'weekly')),
    weekday        INTEGER NOT NULL DEFAULT 0 CHECK (weekday BETWEEN 0 AND 6), -- 0 = Sunday
    hour           INTEGER NOT NULL CHECK (hour BETWEEN 0 AND 23),
    keep_daily     INTEGER NOT NULL DEFAULT 7,
    keep_weekly    INTEGER NOT NULL DEFAULT 4,
    keep_monthly   INTEGER NOT NULL DEFAULT 6,
    enabled        INTEGER NOT NULL DEFAULT 1,
    last_run_day   TEXT    NOT NULL DEFAULT '', -- server date of the last scheduled run
    created_at     INTEGER NOT NULL
);

CREATE TABLE backup_runs (
    id               INTEGER PRIMARY KEY,
    plan_id          INTEGER REFERENCES backup_plans (id) ON DELETE SET NULL,
    destination_id   INTEGER REFERENCES backup_destinations (id) ON DELETE SET NULL,
    destination_name TEXT    NOT NULL,
    title            TEXT    NOT NULL,
    origin           TEXT    NOT NULL CHECK (origin IN ('manual', 'schedule', 'pre_restore')),
    state            TEXT    NOT NULL CHECK (state IN ('running', 'done', 'partial', 'failed')),
    job_id           TEXT    NOT NULL DEFAULT '',
    snapshots        INTEGER NOT NULL DEFAULT 0,
    failures         INTEGER NOT NULL DEFAULT 0,
    bytes            INTEGER NOT NULL DEFAULT 0,
    added            INTEGER NOT NULL DEFAULT 0,
    error            TEXT    NOT NULL DEFAULT '',
    started_at       INTEGER NOT NULL,
    finished_at      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX backup_runs_started ON backup_runs (started_at);
