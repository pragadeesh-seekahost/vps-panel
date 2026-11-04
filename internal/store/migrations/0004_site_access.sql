-- Phase 4: cron jobs, SSH/SFTP access and site-scoped panel users.

CREATE TABLE cron_jobs (
    id          INTEGER PRIMARY KEY,
    site_id     INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    label       TEXT    NOT NULL DEFAULT '',
    schedule    TEXT    NOT NULL,
    command     TEXT    NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    created_at  INTEGER NOT NULL
);
CREATE INDEX cron_jobs_site ON cron_jobs (site_id);

-- How the site's system user may log in over SSH: none, sftp (chrooted to
-- the site's home) or shell.
ALTER TABLE sites ADD COLUMN ssh_mode TEXT NOT NULL DEFAULT 'none' CHECK (ssh_mode IN ('none', 'sftp', 'shell'));
ALTER TABLE sites ADD COLUMN ssh_password INTEGER NOT NULL DEFAULT 0;

CREATE TABLE ssh_keys (
    id          INTEGER PRIMARY KEY,
    site_id     INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    label       TEXT    NOT NULL,
    public_key  TEXT    NOT NULL,           -- one authorized_keys line, normalised
    fingerprint TEXT    NOT NULL,           -- SHA256:...
    created_at  INTEGER NOT NULL,
    UNIQUE (site_id, fingerprint)
);

-- Sites a site_manager or viewer may see. Owners and admins see all.
CREATE TABLE user_site_scopes (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, site_id)
);
