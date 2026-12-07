-- The panel's state. Times are Unix seconds (UTC); days and hours are the
-- server's ("2026-12-03", "2026-12-03T10").

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- One row: whether the owner has claimed the server.
CREATE TABLE claim (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    token_hash BLOB,
    expires_at INTEGER NOT NULL DEFAULT 0,
    claimed_at INTEGER NOT NULL DEFAULT 0
);
INSERT INTO claim (id) VALUES (1);

-- ---------------------------------------------------------------- accounts

CREATE TABLE users (
    id                   INTEGER PRIMARY KEY,
    email                TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    password_hash        TEXT    NOT NULL,
    role                 TEXT    NOT NULL CHECK (role IN ('owner', 'admin', 'site_manager', 'viewer')),
    totp_secret_enc      BLOB,
    totp_enabled         INTEGER NOT NULL DEFAULT 0,
    totp_last_step       INTEGER NOT NULL DEFAULT 0,
    failed_logins        INTEGER NOT NULL DEFAULT 0,
    locked_until         INTEGER NOT NULL DEFAULT 0,
    created_at           INTEGER NOT NULL,
    updated_at           INTEGER NOT NULL,
    must_change_password INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX users_one_owner ON users (role) WHERE role = 'owner';

CREATE TABLE recovery_codes (
    id        INTEGER PRIMARY KEY,
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash BLOB    NOT NULL,
    used_at   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

-- confirmed_until: sensitive actions need the password entered after
-- this time is past (signing in counts).
CREATE TABLE sessions (
    token_hash      BLOB    PRIMARY KEY,
    public_id       TEXT    NOT NULL UNIQUE,
    user_id         INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    csrf_token      TEXT    NOT NULL,
    ip              TEXT    NOT NULL,
    user_agent      TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    last_seen_at    INTEGER NOT NULL,
    expires_at      INTEGER NOT NULL,
    confirmed_until INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX sessions_user ON sessions (user_id);

-- The two-step code asked for after a correct password.
CREATE TABLE login_challenges (
    token_hash BLOB    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    attempts   INTEGER NOT NULL DEFAULT 0,
    expires_at INTEGER NOT NULL
);

-- Append-only, hash-chained: hash = SHA-256(prev_hash || canonical row).
CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY,
    ts         INTEGER NOT NULL,
    actor_id   INTEGER,
    actor      TEXT    NOT NULL,
    ip         TEXT    NOT NULL,
    user_agent TEXT    NOT NULL,
    action     TEXT    NOT NULL,
    target     TEXT    NOT NULL,
    details    TEXT    NOT NULL,
    result     TEXT    NOT NULL,
    prev_hash  TEXT    NOT NULL,
    hash       TEXT    NOT NULL
);
CREATE INDEX audit_log_ts ON audit_log (ts);

-- ---------------------------------------------------------------- alerts

-- series "fs.used_pct:*" means every filesystem; the condition must hold
-- for_seconds before the alert fires.
CREATE TABLE alert_rules (
    id          INTEGER PRIMARY KEY,
    kind        TEXT    NOT NULL CHECK (kind IN ('metric', 'service')),
    name        TEXT    NOT NULL,
    series      TEXT    NOT NULL DEFAULT '',
    threshold   REAL    NOT NULL DEFAULT 0,
    for_seconds INTEGER NOT NULL DEFAULT 0,
    severity    TEXT    NOT NULL DEFAULT 'warning' CHECK (severity IN ('warning', 'critical')),
    enabled     INTEGER NOT NULL DEFAULT 1
);
INSERT INTO alert_rules (kind, name, series, threshold, for_seconds, severity) VALUES
    ('metric',  'High CPU usage',        'cpu.used_pct',     90, 600, 'warning'),
    ('metric',  'High memory usage',     'mem.used_pct',     90, 300, 'warning'),
    ('metric',  'Swap heavily used',     'swap.used_pct',    80, 600, 'warning'),
    ('metric',  'Disk almost full',      'fs.used_pct:*',    85,   0, 'warning'),
    ('metric',  'Disk full',             'fs.used_pct:*',    95,   0, 'critical'),
    ('metric',  'Running out of inodes', 'fs.inodes_pct:*',  90,   0, 'warning'),
    ('service', 'Service stopped',       '',                  0, 120, 'critical');

-- subject: the mount point, the unit name, or ''.
CREATE TABLE alert_events (
    id          INTEGER PRIMARY KEY,
    rule_id     INTEGER NOT NULL REFERENCES alert_rules (id) ON DELETE CASCADE,
    subject     TEXT    NOT NULL,
    state       TEXT    NOT NULL CHECK (state IN ('firing', 'resolved')),
    value       REAL    NOT NULL,
    message     TEXT    NOT NULL,
    started_at  INTEGER NOT NULL,
    resolved_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX alert_events_started ON alert_events (started_at);
CREATE INDEX alert_events_firing ON alert_events (state) WHERE state = 'firing';

-- config_enc: JSON with passwords and tokens, sealed with secret.key.
CREATE TABLE notifiers (
    id           INTEGER PRIMARY KEY,
    kind         TEXT    NOT NULL CHECK (kind IN ('email', 'webhook', 'slack', 'discord', 'telegram')),
    name         TEXT    NOT NULL,
    config_enc   BLOB    NOT NULL,
    enabled      INTEGER NOT NULL DEFAULT 1,
    last_sent_at INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT    NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL
);

-- ---------------------------------------------------------------- jobs

-- target is what the job locks ("stack", "site:example.com"); steps is a
-- JSON array of step names and step the current one.
CREATE TABLE jobs (
    id          TEXT    PRIMARY KEY,
    kind        TEXT    NOT NULL,
    target      TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    state       TEXT    NOT NULL CHECK (state IN ('running', 'succeeded', 'failed', 'interrupted')),
    steps       TEXT    NOT NULL,
    step        INTEGER NOT NULL DEFAULT 0,
    log         TEXT    NOT NULL DEFAULT '',
    error       TEXT    NOT NULL DEFAULT '',
    actor_id    INTEGER,
    created_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX jobs_created ON jobs (created_at);

-- ---------------------------------------------------------------- sites

-- domain is lowercase ASCII (IDNA); slug names the system user and files;
-- ssl_hosts lists the names the certificate covers, space-separated;
-- ssl_source is '', 'letsencrypt' or 'custom' (never renewed by the panel);
-- php_settings and app are JSON ('' for defaults or no app); app_env is
-- sealed with secret.key; staging_of is the live site of a staging copy.
CREATE TABLE sites (
    id           INTEGER PRIMARY KEY,
    domain       TEXT    NOT NULL UNIQUE,
    slug         TEXT    NOT NULL UNIQUE,
    system_user  TEXT    NOT NULL UNIQUE,
    kind         TEXT    NOT NULL CHECK (kind IN ('php', 'static', 'node', 'python')),
    php_version  TEXT    NOT NULL DEFAULT '',
    www          TEXT    NOT NULL DEFAULT 'apex' CHECK (www IN ('apex', 'www', 'off')),
    state        TEXT    NOT NULL CHECK (state IN ('creating', 'active', 'error', 'deleting')),
    ssl_state    TEXT    NOT NULL DEFAULT 'none' CHECK (ssl_state IN ('none', 'pending', 'active', 'error')),
    ssl_expires  INTEGER NOT NULL DEFAULT 0,
    ssl_error    TEXT    NOT NULL DEFAULT '',
    ssl_hosts    TEXT    NOT NULL DEFAULT '',
    force_https  INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    ssh_mode     TEXT    NOT NULL DEFAULT 'none' CHECK (ssh_mode IN ('none', 'sftp', 'shell')),
    ssh_password INTEGER NOT NULL DEFAULT 0,
    php_settings TEXT    NOT NULL DEFAULT '',
    ssl_source   TEXT    NOT NULL DEFAULT '',
    app          TEXT    NOT NULL DEFAULT '',
    app_env      BLOB    NOT NULL DEFAULT x'',
    staging_of   INTEGER REFERENCES sites (id)
);

CREATE TABLE site_aliases (
    name    TEXT    PRIMARY KEY,
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE
);

CREATE TABLE site_redirects (
    id       INTEGER PRIMARY KEY,
    site_id  INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    source   TEXT    NOT NULL,
    target   TEXT    NOT NULL,
    code     INTEGER NOT NULL CHECK (code IN (301, 302)),
    UNIQUE (site_id, source)
);

CREATE TABLE cron_jobs (
    id         INTEGER PRIMARY KEY,
    site_id    INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    label      TEXT    NOT NULL DEFAULT '',
    schedule   TEXT    NOT NULL,
    command    TEXT    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL
);
CREATE INDEX cron_jobs_site ON cron_jobs (site_id);

-- public_key is one normalised authorized_keys line.
CREATE TABLE ssh_keys (
    id          INTEGER PRIMARY KEY,
    site_id     INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    label       TEXT    NOT NULL,
    public_key  TEXT    NOT NULL,
    fingerprint TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    UNIQUE (site_id, fingerprint)
);

-- The sites a site manager or viewer may see; owners and admins see all.
CREATE TABLE user_site_scopes (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, site_id)
);

CREATE TABLE apps (
    site_id      INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    kind         TEXT    NOT NULL CHECK (kind IN ('wordpress')),
    admin_user   TEXT    NOT NULL DEFAULT '',
    db_name      TEXT    NOT NULL DEFAULT '',
    db_user      TEXT    NOT NULL DEFAULT '',
    cron_job_id  INTEGER NOT NULL DEFAULT 0,
    installed_at INTEGER NOT NULL
);

-- ---------------------------------------------------------------- malware

-- official: ClamAV's own signatures were used.
CREATE TABLE malware_scans (
    id          INTEGER PRIMARY KEY,
    site_id     INTEGER REFERENCES sites (id) ON DELETE SET NULL,
    site_domain TEXT    NOT NULL,
    origin      TEXT    NOT NULL CHECK (origin IN ('manual', 'schedule')),
    state       TEXT    NOT NULL CHECK (state IN ('running', 'done', 'failed')),
    scanned     INTEGER NOT NULL DEFAULT 0,
    found       INTEGER NOT NULL DEFAULT 0,
    official    INTEGER NOT NULL DEFAULT 0,
    error       TEXT    NOT NULL DEFAULT '',
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX malware_scans_started ON malware_scans (started_at);

-- One row per file and signature. "gone": a later scan no longer found it;
-- "ignored" findings stay quiet in later scans. source: a site scan, an
-- upload through the file manager, or a file the agent's watcher checked.
CREATE TABLE malware_findings (
    id            INTEGER PRIMARY KEY,
    site_id       INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    path          TEXT    NOT NULL,
    signature     TEXT    NOT NULL,
    status        TEXT    NOT NULL CHECK (status IN ('open', 'quarantined', 'deleted', 'ignored', 'restored', 'gone')),
    quarantine_id TEXT    NOT NULL DEFAULT '',
    first_seen    INTEGER NOT NULL,
    last_seen     INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    source        TEXT    NOT NULL DEFAULT 'scan' CHECK (source IN ('scan', 'upload', 'watch')),
    UNIQUE (site_id, path, signature)
);

-- ---------------------------------------------------------------- backups

-- A restic repository. config_enc holds the whole destination with its
-- keys and the repository password, sealed with secret.key; summary says
-- where it is, without secrets.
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

-- site_ids is JSON, used when all_sites = 0; weekday 0 is Sunday;
-- last_run_day is the server date of the last scheduled run.
CREATE TABLE backup_plans (
    id             INTEGER PRIMARY KEY,
    name           TEXT    NOT NULL,
    destination_id INTEGER NOT NULL REFERENCES backup_destinations (id) ON DELETE RESTRICT,
    all_sites      INTEGER NOT NULL DEFAULT 1,
    site_ids       TEXT    NOT NULL DEFAULT '[]',
    include_system INTEGER NOT NULL DEFAULT 1,
    frequency      TEXT    NOT NULL CHECK (frequency IN ('daily', 'weekly')),
    weekday        INTEGER NOT NULL DEFAULT 0 CHECK (weekday BETWEEN 0 AND 6),
    hour           INTEGER NOT NULL CHECK (hour BETWEEN 0 AND 23),
    keep_daily     INTEGER NOT NULL DEFAULT 7,
    keep_weekly    INTEGER NOT NULL DEFAULT 4,
    keep_monthly   INTEGER NOT NULL DEFAULT 6,
    enabled        INTEGER NOT NULL DEFAULT 1,
    last_run_day   TEXT    NOT NULL DEFAULT '',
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

-- ---------------------------------------------------------------- visitor stats

-- Read from each site's own web server log. Visitors are counted once a
-- day from keyed hashes kept only until the day is over: no address is
-- stored.

-- Where the next read of a site's log starts.
CREATE TABLE site_stats_cursor (
    site_id      INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    inode        INTEGER NOT NULL,
    pos          INTEGER NOT NULL,
    collected_at INTEGER NOT NULL,
    geo          INTEGER NOT NULL DEFAULT 0
);

-- Kept about 13 months.
CREATE TABLE site_stats_daily (
    site_id    INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    day        TEXT    NOT NULL,
    visitors   INTEGER NOT NULL DEFAULT 0,
    page_views INTEGER NOT NULL DEFAULT 0,
    requests   INTEGER NOT NULL DEFAULT 0,
    bytes      INTEGER NOT NULL DEFAULT 0,
    bots       INTEGER NOT NULL DEFAULT 0,
    s2xx       INTEGER NOT NULL DEFAULT 0,
    s3xx       INTEGER NOT NULL DEFAULT 0,
    s4xx       INTEGER NOT NULL DEFAULT 0,
    s5xx       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (site_id, day)
) WITHOUT ROWID;

-- Kept a week, for today's chart.
CREATE TABLE site_stats_hourly (
    site_id    INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    hour       TEXT    NOT NULL,
    visitors   INTEGER NOT NULL DEFAULT 0,
    page_views INTEGER NOT NULL DEFAULT 0,
    requests   INTEGER NOT NULL DEFAULT 0,
    bytes      INTEGER NOT NULL DEFAULT 0,
    bots       INTEGER NOT NULL DEFAULT 0,
    s2xx       INTEGER NOT NULL DEFAULT 0,
    s3xx       INTEGER NOT NULL DEFAULT 0,
    s4xx       INTEGER NOT NULL DEFAULT 0,
    s5xx       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (site_id, hour)
) WITHOUT ROWID;

-- Today's and yesterday's visitors, to count each once a day.
CREATE TABLE site_stats_seen (
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    day     TEXT    NOT NULL,
    hash    TEXT    NOT NULL,
    PRIMARY KEY (site_id, day, hash)
) WITHOUT ROWID;

-- Top pages, referrers, countries and missing pages per day (kept about 5
-- weeks) and per month ("2026-12", kept about 13 months). Entries past a
-- period's cap are added up under key ''.
CREATE TABLE site_stats_top (
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    period  TEXT    NOT NULL,
    kind    TEXT    NOT NULL,
    key     TEXT    NOT NULL,
    count   INTEGER NOT NULL,
    PRIMARY KEY (site_id, period, kind, key)
) WITHOUT ROWID;

-- ---------------------------------------------------------------- disk usage

-- One row per site and day (the day's last measure), kept 13 months.
CREATE TABLE site_usage (
    site_id           INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    day               TEXT    NOT NULL,
    files             INTEGER NOT NULL,
    databases         INTEGER NOT NULL,
    backups_here      INTEGER NOT NULL,
    backups_elsewhere INTEGER NOT NULL,
    PRIMARY KEY (site_id, day)
) WITHOUT ROWID;

-- The last measure in full (JSON), and the last day a growth alert went out.
CREATE TABLE site_usage_detail (
    site_id     INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    measured_at INTEGER NOT NULL,
    detail      TEXT    NOT NULL,
    alerted_day TEXT    NOT NULL DEFAULT ''
);
