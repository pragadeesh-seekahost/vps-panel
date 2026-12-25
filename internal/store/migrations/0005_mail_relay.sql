-- Website email: the email service every website's email goes out through. One row; the
-- settings, password included, are sealed. Turning website email off keeps them for next time.
CREATE TABLE mail_relay (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    config_enc BLOB    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);
