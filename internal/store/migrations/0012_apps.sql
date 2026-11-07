-- foreign_keys: off
-- Node.js and Python apps. The site type check gains 'node' and 'python',
-- which in SQLite means rebuilding the table (the runner switches foreign
-- keys off for this migration and checks them before committing, so no
-- site's aliases, keys or cron jobs are touched). Apps keep their settings
-- as JSON ('' for other sites) and their environment variables sealed with
-- the server's secret key.
CREATE TABLE sites_new (
    id           INTEGER PRIMARY KEY,
    domain       TEXT    NOT NULL UNIQUE,  -- primary domain, lowercase ASCII (IDNA)
    slug         TEXT    NOT NULL UNIQUE,  -- used for the system user and file names
    system_user  TEXT    NOT NULL UNIQUE,
    kind         TEXT    NOT NULL CHECK (kind IN ('php', 'static', 'node', 'python')),
    php_version  TEXT    NOT NULL DEFAULT '',
    www          TEXT    NOT NULL DEFAULT 'apex' CHECK (www IN ('apex', 'www', 'off')),
    state        TEXT    NOT NULL CHECK (state IN ('creating', 'active', 'error', 'deleting')),
    ssl_state    TEXT    NOT NULL DEFAULT 'none' CHECK (ssl_state IN ('none', 'pending', 'active', 'error')),
    ssl_expires  INTEGER NOT NULL DEFAULT 0,
    ssl_error    TEXT    NOT NULL DEFAULT '',
    ssl_hosts    TEXT    NOT NULL DEFAULT '',  -- space-separated names the certificate covers
    force_https  INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    ssh_mode     TEXT    NOT NULL DEFAULT 'none' CHECK (ssh_mode IN ('none', 'sftp', 'shell')),
    ssh_password INTEGER NOT NULL DEFAULT 0,
    php_settings TEXT    NOT NULL DEFAULT '',
    ssl_source   TEXT    NOT NULL DEFAULT '',
    app          TEXT    NOT NULL DEFAULT '',
    app_env      BLOB    NOT NULL DEFAULT x''
);
INSERT INTO sites_new (id, domain, slug, system_user, kind, php_version, www, state, ssl_state, ssl_expires, ssl_error, ssl_hosts,
                       force_https, created_at, ssh_mode, ssh_password, php_settings, ssl_source)
SELECT id, domain, slug, system_user, kind, php_version, www, state, ssl_state, ssl_expires, ssl_error, ssl_hosts,
       force_https, created_at, ssh_mode, ssh_password, php_settings, ssl_source FROM sites;
DROP TABLE sites;
ALTER TABLE sites_new RENAME TO sites;
