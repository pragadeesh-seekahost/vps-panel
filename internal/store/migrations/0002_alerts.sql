-- Phase 2: alert rules, alert history and notification channels.

CREATE TABLE alert_rules (
    id          INTEGER PRIMARY KEY,
    kind        TEXT    NOT NULL CHECK (kind IN ('metric', 'service')),
    name        TEXT    NOT NULL,
    series      TEXT    NOT NULL DEFAULT '', -- metric rules; "fs.used_pct:*" = every filesystem
    threshold   REAL    NOT NULL DEFAULT 0,
    for_seconds INTEGER NOT NULL DEFAULT 0,  -- condition must hold this long before firing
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

CREATE TABLE alert_events (
    id          INTEGER PRIMARY KEY,
    rule_id     INTEGER NOT NULL REFERENCES alert_rules (id) ON DELETE CASCADE,
    subject     TEXT    NOT NULL, -- mount point, unit name, or ''
    state       TEXT    NOT NULL CHECK (state IN ('firing', 'resolved')),
    value       REAL    NOT NULL,
    message     TEXT    NOT NULL,
    started_at  INTEGER NOT NULL,
    resolved_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX alert_events_started ON alert_events (started_at);
CREATE INDEX alert_events_firing ON alert_events (state) WHERE state = 'firing';

CREATE TABLE notifiers (
    id           INTEGER PRIMARY KEY,
    kind         TEXT    NOT NULL CHECK (kind IN ('email', 'webhook', 'slack', 'discord', 'telegram')),
    name         TEXT    NOT NULL,
    config_enc   BLOB    NOT NULL, -- JSON, sealed with secret.key (holds passwords and tokens)
    enabled      INTEGER NOT NULL DEFAULT 1,
    last_sent_at INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT    NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL
);
