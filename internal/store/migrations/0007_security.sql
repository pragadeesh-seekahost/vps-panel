-- Phase 6: malware scans and what they found.

CREATE TABLE malware_scans (
    id          INTEGER PRIMARY KEY,
    site_id     INTEGER REFERENCES sites (id) ON DELETE SET NULL,
    site_domain TEXT    NOT NULL,
    origin      TEXT    NOT NULL CHECK (origin IN ('manual', 'schedule')),
    state       TEXT    NOT NULL CHECK (state IN ('running', 'done', 'failed')),
    scanned     INTEGER NOT NULL DEFAULT 0,
    found       INTEGER NOT NULL DEFAULT 0,
    official    INTEGER NOT NULL DEFAULT 0, -- ClamAV's own signatures were used
    error       TEXT    NOT NULL DEFAULT '',
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX malware_scans_started ON malware_scans (started_at);

-- One row per file and signature. "gone" means a later scan no longer
-- found it; "ignored" findings are kept quiet in later scans.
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
    UNIQUE (site_id, path, signature)
);
