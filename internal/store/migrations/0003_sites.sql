-- Phase 3: background jobs and websites.

CREATE TABLE jobs (
    id          TEXT    PRIMARY KEY,
    kind        TEXT    NOT NULL,          -- e.g. stack.install, site.create
    target      TEXT    NOT NULL,          -- resource it locks, e.g. "stack" or "site:example.com"
    title       TEXT    NOT NULL,          -- shown in the UI
    state       TEXT    NOT NULL CHECK (state IN ('running', 'succeeded', 'failed', 'interrupted')),
    steps       TEXT    NOT NULL,          -- JSON array of step names
    step        INTEGER NOT NULL DEFAULT 0, -- index of the current step
    log         TEXT    NOT NULL DEFAULT '',
    error       TEXT    NOT NULL DEFAULT '',
    actor_id    INTEGER,
    created_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX jobs_created ON jobs (created_at);

CREATE TABLE sites (
    id           INTEGER PRIMARY KEY,
    domain       TEXT    NOT NULL UNIQUE,  -- primary domain, lowercase ASCII (IDNA)
    slug         TEXT    NOT NULL UNIQUE,  -- used for the system user and file names
    system_user  TEXT    NOT NULL UNIQUE,
    kind         TEXT    NOT NULL CHECK (kind IN ('php', 'static')),
    php_version  TEXT    NOT NULL DEFAULT '',
    www          TEXT    NOT NULL DEFAULT 'apex' CHECK (www IN ('apex', 'www', 'off')),
    state        TEXT    NOT NULL CHECK (state IN ('creating', 'active', 'error', 'deleting')),
    ssl_state    TEXT    NOT NULL DEFAULT 'none' CHECK (ssl_state IN ('none', 'pending', 'active', 'error')),
    ssl_expires  INTEGER NOT NULL DEFAULT 0,
    ssl_error    TEXT    NOT NULL DEFAULT '',
    ssl_hosts    TEXT    NOT NULL DEFAULT '',  -- space-separated names the certificate covers
    force_https  INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL
);

-- Extra domain names served by a site (the primary domain is in sites).
CREATE TABLE site_aliases (
    name    TEXT    PRIMARY KEY,
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE
);
