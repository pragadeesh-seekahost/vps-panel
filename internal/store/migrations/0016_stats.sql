-- Visitor stats per site, read from the site's own web server log by the
-- panel every few minutes. Days and hours are the server's ("2026-12-03",
-- "2026-12-03T10"). Visitors are counted once per day from keyed hashes
-- that are kept only until the day is over: no address is stored.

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

-- The visitors of today and yesterday, to count each once a day.
CREATE TABLE site_stats_seen (
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    day     TEXT    NOT NULL,
    hash    TEXT    NOT NULL,
    PRIMARY KEY (site_id, day, hash)
) WITHOUT ROWID;

-- Top pages, referrers, countries and missing pages, per day (period
-- "2026-12-03", kept about 5 weeks) and per month ("2026-12", kept about 13
-- months). Entries past the cap of a period are added up under key ''.
CREATE TABLE site_stats_top (
    site_id INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    period  TEXT    NOT NULL,
    kind    TEXT    NOT NULL,
    key     TEXT    NOT NULL,
    count   INTEGER NOT NULL,
    PRIMARY KEY (site_id, period, kind, key)
) WITHOUT ROWID;
