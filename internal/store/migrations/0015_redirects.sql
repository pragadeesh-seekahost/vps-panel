-- Redirects per site (written into the site's Nginx config as exact
-- paths). position keeps the order people see.
CREATE TABLE site_redirects (
    id         INTEGER PRIMARY KEY,
    site_id    INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    source     TEXT    NOT NULL,
    target     TEXT    NOT NULL,
    code       INTEGER NOT NULL CHECK (code IN (301, 302)),
    UNIQUE (site_id, source)
);
