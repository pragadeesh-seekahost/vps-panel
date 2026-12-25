-- The Git repository a website deploys from. check_error is why the last automatic check could
-- not reach it ('' when it could); checked_at is when that check ran.
CREATE TABLE site_git (
    site_id     INTEGER PRIMARY KEY REFERENCES sites (id) ON DELETE CASCADE,
    repo        TEXT    NOT NULL,
    branch      TEXT    NOT NULL,
    auto_deploy INTEGER NOT NULL DEFAULT 0,
    check_error TEXT    NOT NULL DEFAULT '',
    checked_at  INTEGER NOT NULL DEFAULT 0
);

-- A website's deploys; the job that ran each one keeps its state and log. commit_sha is the
-- commit deployed or, until the code is fetched, the one an automatic deploy set out to deploy.
CREATE TABLE site_deploys (
    job_id     TEXT    PRIMARY KEY REFERENCES jobs (id),
    site_id    INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    auto       INTEGER NOT NULL DEFAULT 0,
    commit_sha TEXT    NOT NULL DEFAULT '',
    subject    TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX site_deploys_site ON site_deploys (site_id);
