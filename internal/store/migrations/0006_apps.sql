-- Phase 5: apps installed on sites by the panel (WordPress first).
CREATE TABLE apps (
    site_id      INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    kind         TEXT    NOT NULL CHECK (kind IN ('wordpress')),
    admin_user   TEXT    NOT NULL DEFAULT '',
    db_name      TEXT    NOT NULL DEFAULT '',
    db_user      TEXT    NOT NULL DEFAULT '',
    cron_job_id  INTEGER NOT NULL DEFAULT 0,
    installed_at INTEGER NOT NULL
);
