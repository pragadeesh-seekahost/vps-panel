-- Disk space per site, measured in the background every few hours: the
-- site's files, its databases and its backups (on this server and
-- elsewhere). One row per day (the day's last measure), kept 13 months.
CREATE TABLE site_usage (
    site_id           INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    day               TEXT    NOT NULL,
    files             INTEGER NOT NULL,
    databases         INTEGER NOT NULL,
    backups_here      INTEGER NOT NULL,
    backups_elsewhere INTEGER NOT NULL,
    PRIMARY KEY (site_id, day)
) WITHOUT ROWID;

-- The last measure in full (JSON: largest folders and files, each
-- database and backup destination), and the last day a growth alert went
-- out.
CREATE TABLE site_usage_detail (
    site_id     INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    measured_at INTEGER NOT NULL,
    detail      TEXT    NOT NULL,
    alerted_day TEXT    NOT NULL DEFAULT ''
);
