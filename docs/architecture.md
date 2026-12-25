# Architecture

How the panel is built (version 1.0.0-beta.1) and the rules new code follows.

## Code layout

One Go binary, `skpanel`, holds every process below. `web/` is the React app, embedded into the binary at build time.

| Package | Job |
|---|---|
| `cmd/skpanel` | Commands. `serve.go` builds the panel in steps (open stores, start services, schedule background work, serve) |
| `cmd/skpanel-release` | Builds and signs the update repository |
| `internal/agent` | The root agent: one file per area (`ops_site.go`, `ops_backup.go` …), one `Validate()` per request type |
| `internal/agentproto` | Requests and results between panel and agent, one file per area |
| `internal/agentclient` | The panel's client for the agent |
| `internal/api` | HTTP routes (`routes.go`, one table), one `*_handlers.go` file per area |
| `internal/auth`, `internal/audit` | Accounts, logins, sessions, claim; the hash-chained activity log |
| `internal/sites`, `internal/stack` | Websites (panel side); validation and Nginx/PHP templates |
| `internal/backup`, `internal/security`, `internal/stats`, `internal/usage` | Backups, protection and malware scans, visitor stats, disk usage |
| `internal/sitemail`, `internal/relay`, `internal/smtpclient` | Website email: settings and log (panel side); Postfix's files and log reading; signing in to an email service |
| `internal/gitrepo` | Git deploy: repository addresses and branch names, and Git's errors in plain words |
| `internal/metrics`, `internal/alerts` | Monitoring history; alert rules and notifications |
| `internal/jobs`, `internal/schedule` | Background jobs with logs; the one timer loop for all periodic work |
| `internal/store` | `state.db`: the schema (`migrations/0001_schema.sql`, later steps only add so the release before can still run on it) and history clean-up |
| `internal/updater`, `internal/release` | Signed updates with rollback; the repository format |
| `internal/fsworker` | File operations as the site's own user |
| `internal/fault`, `internal/format`, `internal/atomicfile`, `internal/secretbox` | Shared errors, sizes and short text, safe file replace, encryption at rest |
| `internal/platform`, `internal/sysinfo`, `internal/doctor`, `internal/support` | Supported Ubuntu releases; host facts; `skpanel doctor`; support bundle |

**Rules.**

- Services return `fault.ErrNotFound`, `fault.Invalid`, `jobs.ErrBusy` or an agent error. `api.Server.fail` turns them into HTTP status codes in one place.
- Periodic work is a `schedule.Task` returned by its service's `Tasks()`; nothing starts its own ticker.
- The agent downloads tools (restic, WP-CLI, phpMyAdmin) only through `download.go`, which checks the size limit and checksum.
- Sizes and shortened text for people come from `internal/format`.
- Functions stay under 60 lines and files under 500. Comments only explain a security safeguard or an OS quirk.
- The web app: one `request` in `web/src/api/`, one file per area; pages load on demand; ESLint and Prettier run in CI.


## Processes

| Process | User | Listens on | Job |
|---|---|---|---|
| `skpanel serve` | `skpanel` | `:8443` (TLS) | HTTP API, embedded UI, auth, jobs, metrics, background work |
| `skpanel agent` | root | `/run/skpanel/agent.sock` | The only code that changes the system |
| `skpanel update` | root, from `skpanel-update.timer` (hourly) or `skpanel-update-now.service` | — | TUF client, stage, switch, health gate, rollback |
| `skpanel firstboot` | root, once, from `skpanel-firstboot.service` | — | Machine id, SSH host keys and swap on servers built from the image |
| `skpanel claim-token`, `skpanel admin …` | root, then drops to `skpanel` | — | Recovery from the root shell; acts on the database directly |

`skpanel serve` refuses to start as root. The agent refuses to start as non-root unless `--dev` is passed.

## Agent protocol

Defined in `internal/agentproto`:

- One JSON `Request{op, params}` per connection, answered by one `Response{ok, result | error}`.
- Messages are capped at 1 MiB.

Every connection passes two checks before any byte is parsed:

1. **Filesystem permission.** The socket is `root:skpanel 0660`.
2. **Kernel-verified peer uid** (`SO_PEERCRED`). Only uid 0 and the panel user's uid are accepted.

### Adding an operation

1. Add the op name and its param/result types to `internal/agentproto`.
2. In `internal/agent`, give the params type a `Validate()` method. It is an allow-list: reject anything not explicitly permitted (unit names, domains, usernames, paths, ports).
3. Register the op with `agent.Typed(fn)`. This rejects unknown JSON fields and calls `Validate()` before `fn` runs.
4. Run external commands with `exec.CommandContext(ctx, bin, args...)`, putting `--` before user-derived arguments. **Never use `sh -c`.**
5. Return an `*agentproto.Error` for failures the user should see. Any other error is logged and reported as a generic `internal` error.
6. Add tests next to `server_test.go`. Cover the happy path, every validation rejection, and a check that a rejected request never reaches the system (fakes record calls).

## HTTP API

- **Routes** live in `internal/api`. JSON errors use the shape `{"error":{"code","message"}}`.
- **Every response gets:**
  - strict CSP (`script-src 'self'`, no inline script)
  - `X-Frame-Options: DENY`
  - `nosniff`
  - `Referrer-Policy: no-referrer`
  - COOP/CORP
- **Every request:**
  - has its body capped at 1 MiB
  - is logged as structured JSON (method, path, status, duration, request id)
- `/api/v1/*` responses are `Cache-Control: no-store`.
- `/healthz` returns 200 only when the agent answers a ping. The updater uses it as its health gate.
- The SPA falls back to `index.html` for client routes. Fingerprinted `assets/*` are served as immutable.

## Identity and sessions (`internal/auth`)

**Database.** `state.db` is created from one schema file. A database from a 0.9 test release is refused (`skpanel db check` says so before the installer changes anything). Jobs, alert history and the activity log are kept for one year; the activity log's chain stays verifiable from the first kept entry.

**Claim.** On first start the panel issues a 16-character claim code:

- Stored as a SHA-256 hash with a 7-day expiry.
- Written in plain text to `/var/lib/skpanel/claim-token` (0600), which the root-run SSH login message reads.
- After a correct code, the browser gets a TOTP secret, held in memory against a one-time ticket.
- `claim/complete` creates the owner, enables TOTP, stores hashed recovery codes and marks the server claimed. It all happens in one transaction, so a second claim can never succeed.

**Sign-in.**

1. The password is checked (argon2id, 64 MB, at most 2 at once, memory returned right after; a missing account takes the same time).
2. The panel issues a 5-minute challenge (5 attempts).
3. The challenge is redeemed with a TOTP code or a recovery code.

Accepted TOTP steps only move forward (`totp_last_step`, updated conditionally), so a code cannot be replayed. Two limits apply: a per-IP token bucket (10, refilling one per 30 s), and per-account lockout after 5 failures (1 min, doubling up to 1 h).

**Sessions.**

- The cookie is a 256-bit random token named `__Host-skp_session` (Secure, HttpOnly, SameSite=Strict). The database keeps only its SHA-256.
- Timeouts: 30 min idle, 12 h absolute.
- Every state-changing request needs, in addition:
  - the session's CSRF token in `X-CSRF-Token`
  - a matching `Origin`
  - a JSON body
- Owners and admins without TOTP (only after `skpanel admin disable-2fa`) can do nothing except enrol a new authenticator.

**Activity log.** Every sign-in, failure and change is a row in `audit_log`. Each row's hash covers the previous row's hash and its own fields. `GET /api/v1/audit/verify` re-walks the chain, and `/var/log/skpanel/audit.log` keeps a JSON-lines copy for shipping off the box.

**Secrets at rest.** TOTP seeds (and later SMTP, S3 and backup passwords) are sealed with XChaCha20-Poly1305 using `/var/lib/skpanel/secret.key`. The row's identity is the associated data, so a sealed value cannot be moved to another row.

## Monitoring (`internal/metrics`, `internal/alerts`)

**Collector.** Every 10 seconds the panel process reads `/proc/stat`, `/proc/meminfo`, `/proc/loadavg`, `/proc/net/dev` and `/proc/diskstats`, plus `statfs` for each real filesystem in `/proc/self/mounts` (one per device; snaps and tmpfs skipped). It turns those into series:

- CPU used, iowait and steal (%)
- load 1/5/15
- memory used (% and bytes) and swap used (%)
- network in/out (bytes/s, physical interfaces only)
- disk read/write (bytes/s, whole disks only)
- process count
- per filesystem: used %, bytes, total and inodes %

**History.** Samples go to `/var/lib/skpanel/metrics.db` (0600, separate from `state.db`). Each series name is stored once in `series`; points refer to it by number. Every minute, completed buckets are averaged into the next tier, and points past their tier's retention are deleted:

| Tier | Kept for |
|---|---|
| 10 s (raw) | 48 hours |
| 1 minute | 14 days |
| 5 minutes | 90 days |
| 1 hour | 2 years |

`GET /api/v1/metrics?range=&series=` picks the finest tier that covers the range in at most 400 points. `fs.*:*` selects every filesystem.

**Live.** `GET /api/v1/metrics/live` is a Server-Sent Events stream of each new sample. It re-checks the session every minute and clears the server write timeout for itself.

**Logs.** The agent's `logs.journal` operation runs `journalctl --output=json` with an allow-listed unit (managed services plus the panel's own units), a priority, a time window, a literal search (`--grep`, regex-quoted) and an optional cursor for live tail. Results are capped at 500 entries with messages truncated to 1000 characters. The panel's own `auth.log` is read by the API directly.

**Alerts.** Every 30 s the engine checks enabled rules against the latest sample and the agent's service list:

- **Metric rules** are evaluated per filesystem for `fs.*:*`. They fire once the value has stayed above the threshold for the rule's duration, and resolve only below threshold − 2 points, so a value hovering at the line does not flap.
- **The service rule** watches units that are enabled at boot but not active.
- **Subjects that disappear** (an unmounted disk, for example) resolve their alerts.
- **Stale samples** (older than 2 minutes) are skipped, so a stopped collector never fires or resolves anything.

Firing and resolving are recorded in `alert_events`, and every enabled channel is notified in the background with a 20 s timeout. Channel settings (SMTP passwords, bot tokens, webhook URLs) are sealed with `secret.key` and masked in the API. The last delivery error is kept per channel.

## Web stack and sites (`internal/stack`, `internal/sites`, `internal/jobs`)

**Layers.** `internal/stack` is pure: validation, names, paths and the Nginx/PHP-FPM templates (golden-file tested). The agent (`ops_stack.go`, `ops_site.go`) applies them as root. `internal/sites` in the API process keeps the `sites` table and runs every change as a background job.

**Jobs.** `internal/jobs` runs named steps in a goroutine and persists state, current step and a capped log in the `jobs` table. One job per target (`stack`, `site:<slug>`) at a time. The UI polls `GET /api/v1/jobs/{id}`. Jobs cut short by a restart are marked `interrupted`, and their sites `error`, so the owner can retry.

**Isolation per site** (slug `s` → system user `s_s`):

| Thing | Where | Owner / mode |
|---|---|---|
| Home | `/home/s_s` | `root:s_s 0750`: the user cannot swap its subdirectories for symlinks |
| Document root | `/home/s_s/public` | `s_s 0750`; `www-data` is in group `s_s` to read static files |
| PHP | pool `skp-s` on `/run/php/skp-s-php<version>.sock` | runs as `s_s`; `open_basedir` = home; program-running functions disabled |
| Nginx vhost | `/etc/nginx/skpanel/sites/s.conf` | root; `disable_symlinks if_not_owner` |
| Logs | `/var/log/nginx/skp-s.*`, `/home/s_s/logs/php-error.log` | root / site user |
| Certificate | `/etc/ssl/skpanel/s/` | root, key `0600` |

**Safe changes.** `site.apply` writes the pool and vhost in one file transaction (atomic renames, previous contents and symlinks remembered). It then runs `php-fpm -t` and `nginx -t`; if either fails, every file is put back. The new PHP pool goes live before Nginx points at it; a pool for the old PHP version is removed only after Nginx has switched, so a PHP switch has no downtime.

**Certificates.** Order: preflight (each name resolves, and a test token published through `acme.put` is served back over HTTP) → ACME order with HTTP-01 (tokens in `/var/www/skpanel-acme`, served by every vhost and the default server) → `site.cert` (validated chain/key, root-only) → `site.apply` with TLS. Names that fail the preflight are left off the certificate, as long as the main name passes. A renewal check runs twice a day and renews 30 days before expiry; a failed renewal keeps the working certificate and records the error.

**Default server.** Requests for host names no site claims get a 404 from the panel's own default server, which replaces Ubuntu's welcome page.

## Files, databases, cron and SSH

**Streaming.** `agentproto` frames carry bulk data: `upload: Request, frames…, end → Response` and `download: Request → Response, frames…, end, Response`. `Op.Upload`/`Op.Download` handlers receive an `io.Reader`/`io.Writer`; a download that fails before its first byte returns a plain error, and one that fails later reports it in the trailer (the HTTP handler then aborts the connection so the browser never keeps a truncated file).

**Files.** `internal/fsworker` runs as `skpanel fs-worker --root /home/s_<slug>` with the site user's identity (it refuses to run as root). Every path resolves with `openat2(RESOLVE_BENEATH | RESOLVE_NO_MAGICLINKS)`; writes go to a temporary file that is synced and renamed; deletes never follow links; archive extraction skips links and special files and caps file count and expanded size; set-ID bits cannot be set. Downloads are sent as attachments with `Content-Security-Policy: sandbox`, so a site's HTML never runs on the panel's origin.

**Databases.** Names are `<slug>_<suffix>`; grants escape `_` (a wildcard in database-level privileges). Imports use a temporary user limited to the target database and a client running as the site user with `--sandbox --local-infile=0`. Deleting a site drops its databases and users.

**Cron.** Each site's crontab is generated from the `cron_jobs` table (`%` escaped, one line per job, output kept in `logs/cron-<id>.log` with its exit status) and installed with `crontab -u s_<slug>`. "Run now" runs as the site user in its own process group with a 5-minute limit. The panel writes the crontab inside the database transaction, so a failed install rolls the change back.

**SSH/SFTP.** `/etc/ssh/sshd_config.d/10-skpanel.conf` (read before cloud-init's settings) defines Match blocks for the groups `skp-sftp` (chroot to the home, `internal-sftp -d /public`), `skp-shell` (bash as the site user) and `skp-password` (password logins allowed). Keys come only from root-owned `/etc/ssh/skpanel_keys/<user>.keys`. Every change passes `sshd -t` or is rolled back; root and other accounts are unaffected.

**Panel users.** Roles: owner, admin, site manager, viewer. Site managers and viewers see only the sites in `user_site_scopes`; other sites answer 404 everywhere; viewers cannot change anything. Owners and admins alone reach the server pages, users and site creation/deletion. Accounts created in the panel get a temporary password that must be replaced before any other request succeeds.

## WordPress

**WP-CLI.** Agent op `wp.run` runs the pinned WP-CLI (`/usr/local/lib/skpanel/wp-cli-2.12.0.phar`, SHA-512 checked on download) with the site's PHP version, as the site user, from its public folder, with an allow-list of commands and without `--require/--exec/--path`-style flags. Secrets travel on stdin.

**Install job** (`site:<slug>` target): prepare the folder → create `<slug>_wp` database and user → `core download` → `config create` (random prefix, salts) and hardening constants → `core install` → `core verify-checksums`, sign-in plugin, permalinks, a `php wp-cron.php` cron job every 5 minutes, `apps` row. A failure removes what was created so the install can be retried.

**Toolkit.** Status (version, update, plugins, themes, maintenance) from WP-CLI JSON output; updates run as jobs and end with a checksum check; one-time sign-in via `wp-content/mu-plugins/skpanel-login.php`; certificate issuance moves WordPress to https (`home`, `siteurl`, `search-replace`).

## Security

**Agent** (`internal/agent/ops_security.go`, `ops_firewall.go`, `ops_fail2ban.go`, `ops_sshd.go`, `ops_malware.go`):

- `security.install` installs `ufw`, `fail2ban` (+ `python3-systemd`) or `clamav` (+ `clamav-freshclam`) through the transient-unit apt path, then applies the panel's Fail2ban configuration.
- `security.audit` collects facts for the score: UFW/Fail2ban/ClamAV state, `sshd -T` values and root's key count, unattended upgrades, pending (security) updates from `apt-get -s dist-upgrade`, reboot-required, listening sockets (`ss -ltunp`), world-writable files in public folders.
- `firewall.*`: rules come from `ufw show added`; deletes use the rule's own UFW form. Enabling and removing the last rule that keeps SSH or the panel reachable snapshot `/etc/ufw/user*.rules`, `ufw.conf` and `/etc/default/ufw` and arm an undo timer (persisted in `/var/lib/skpanel/firewall-pending.json`); `firewall.confirm` cancels it.
- `fail2ban.*`: `/etc/fail2ban/jail.d/zz-skpanel.local` plus filters `skpanel` (panel `auth.log`) and `skpanel-wordpress` (POSTs to `wp-login.php`/`xmlrpc.php` answered 200/401/403 in the JSON access logs); `fail2ban-client --test` before reload, rolled back on failure. The settings live in `/etc/skpanel/fail2ban.json`.
- `sshd.*`: server-wide settings stored in `/etc/skpanel/sshd.json`, rendered at the top of the panel's sshd drop-in.
- `malware.*`: `nice ionice clamscan` as the site user over its home (logs excluded), quarantine/restore/purge/delete through the file worker.

**Panel** (`internal/security`): the score is a weighted list of checks (pass = full weight, warning = half, not applicable = left out), each with an optional one-click fix. Malware scans run as jobs on the `malware` target, one site after another; findings are kept per site, path and signature (`malware_findings`), so ignored files stay quiet, quarantined files that reappear reopen, and files cleaned some other way become "no longer found". New findings are announced on every alert channel. A nightly scan runs at the chosen hour once ClamAV is installed.

## Backups

**Agent** (`internal/agent/ops_backup.go`): restic 0.18.1, downloaded on first use to `/usr/local/lib/skpanel/restic-0.18.1` and refused unless the `.bz2` matches the release's published SHA-256. Each call gets the destination (kind, location, keys, repository password) from the panel and passes secrets to restic only in its environment. Operations: `backup.init` (create, or open an existing repository and prove the password), `backup.run` (one site: its home without `tmp` plus SQL dumps staged in `/var/lib/skpanel/backup-staging/<slug>`; or the `system` paths), `backup.forget`, `backup.check`, `backup.snapshots`, `backup.ls` (one folder of the site's public folder and the dumps in a snapshot), `backup.restore`, `backup.ssh_key` (`/etc/skpanel/backup_ssh_key` for SFTP; host keys pinned on first use in `/etc/skpanel/backup_known_hosts`).

**Restore** checks that the snapshot is tagged for the site, restores into `/home/s_<slug>/.skpanel-restore-<random>` (root, 0700; the home itself belongs to root), loads databases from the staged dumps (drop, create, unprivileged import), then either swaps `public` as root (whole folder, staging still sealed) or hands the staged items to the site and moves them with its file worker (chosen items). The staging folder is removed with `os.RemoveAll`, which never follows links.

**Panel** (`internal/backup`): `backup_destinations` (configuration sealed with `secret.key`, keyed by row id), `backup_plans`, `backup_runs`. Plan runs are jobs on the `backup` target, one step per site and one for the panel's settings; a failing site does not stop the others and the run ends *partial*. A single site's "Back up now" and restores run on the site's job target, so its managers can follow them. The scheduler starts a plan once per day after its time (late if another backup still runs; a plan created or changed after today's time first runs at its next time) and checks each used destination weekly (`restic check --read-data-subset=5%`). Failures of scheduled runs and checks are announced on every alert channel.

## Visitor stats (`internal/stats`, `internal/agent/ops_stats.go`)

**Agent.** `site.stats` reads a site's Nginx access log (`/var/log/nginx/skp-<slug>.access.log`, the panel's JSON `skpanel` format) from a cursor (inode, offset) the panel keeps, at most 8 MB per call (`more` asks for the next part). After logrotate renamed the log, the rest of the old one (`.1`, matched by inode) is read first; a log emptied in place is read from the start; a line still being written waits for the next read. Lines are summed per day and hour of the server's clock: requests, bytes, status classes, bots (by browser name), page views (successful `GET`s of pages, not files or WordPress admin calls), top pages, external referrers and 404s. A visitor is HMAC-SHA256(key, day, address, browser), cut to 12 bytes, with its country from the DB-IP Lite country database (`/var/lib/skpanel-geo/`, root's, fetched monthly by `stats.geo`, CC BY 4.0). Addresses never leave the agent.

**Panel.** Every 5 minutes (and when someone opens the Stats tab) the panel reads each site's new lines and adds them, with the new cursor, in one transaction: `site_stats_daily` (13 months), `site_stats_hourly` (a week), `site_stats_seen` (visitor hashes of today and yesterday, so a visitor counts once a day) and `site_stats_top` (per day for 5 weeks and per month for 13 months; at most 1,000 entries per list and period, the rest added up under `''`). Everything is removed with the site. `GET /sites/{id}/stats?range=today|7d|30d|12m` reports totals, a chart series and the top 10 of each list to anyone who can see the site.

## Disk usage (`internal/usage`, `internal/fsworker/usage.go`)

**Files.** `site.usage` runs the file worker (`skpanel fs-worker`) as the site's own user, rooted at `/home/s_<slug>`: it walks the tree with `openat`/`fstatat` and `O_NOFOLLOW`, so links are counted as links and never followed, and root never reads a customer's tree. Sizes are blocks on disk; a hard-linked file counts once (by inode); what the site user cannot read is counted as skipped. It stops at 5 million entries or 128 levels and returns the total, the file count, the 10 largest files and up to 10 largest folders (a folder replaces its parent in the list when it holds 80% of it, so the list shows where the space really is).

**Panel.** Every 6 hours (first 3 minutes after start) and on "Measure now" (a job, `usage:<slug>`), the panel adds the files, the site's MariaDB and PostgreSQL databases (`db.list`) and its backups (the space each destination's snapshots tagged `site:<slug>` added, from `backup.snapshots`). A database server that is stopped or fails keeps its last known sizes and is reported, so it does not read as the databases gone; one that is installed but stopped, on which the site had no databases, is skipped. A failed file walk saves nothing. The last measure is kept in `site_usage_detail`, one row a day in `site_usage` (13 months); both go with the site. "On this server" is files, databases and the backups kept on this server; backups on S3 or SFTP are shown apart. When a site's files and databases grew by 1 GB and half its size since the day before, a "Website growing fast" notice goes to the alert channels, once a day at most. `GET /sites/{id}/usage` (anyone who can see the site), `POST /sites/{id}/usage/measure` (who can change it), and `GET /sites` adds each site's last summary.

## Website email (`internal/sitemail`, `internal/relay`, `internal/agent/ops_mail.go`)

**Agent.** Postfix runs send-only: it listens on the loopback alone, delivers nothing on this server (mail to its own accounts is discarded) and hands every email to the owner's email service (`relayhost`, TLS `secure` against the system CA store, SASL login). `mail.apply` writes `main.cf` and the panel's maps in one file transaction, runs `postfix check` and restarts the release's Postfix unit (`postfix@-.service` before Postfix 3.9.1, `postfix.service` after); a failure puts the files back. Senders on the server's own name get the send-from address. Emails from `sendmail` are not marked as needing SMTPUTF8 (`smtputf8_autodetect_classes = verify`), so one with a non-English subject goes out as 8-bit email to services that do not offer the extension, and the log keeps its letters. `mail.log` reads Postfix's journal lines into one entry per email with a plain-words reason; the site comes from the sending user.

**Panel.** Settings live in `mail_relay`, the password sealed with `secret.key`. Before anything on the server changes, the panel signs in to the service and checks it accepts the send-from address. PHP's `mail()` uses `sendmail`; apps send to `localhost:25` without a login.

## Git deploy (`internal/gitrepo`, `internal/sites/deploy*.go`, `internal/agent/ops_git.go`)

**Agent.** Each site has an ed25519 deploy key in `/etc/skpanel-git/<slug>/` (root:`s_<slug>` 0750; the key 0640, so the site can read it but not replace it; `known_hosts` 0660, pinned on first use). Git runs as the site user, in its home, with `GIT_ALLOW_PROTOCOL=https:ssh`, no prompts, a stall limit, and SSH using only that key and `known_hosts`. Addresses are https or SSH without credentials; every user value follows `--`. `deploy.check` runs `ls-remote` for the branch; `deploy.fetch` initialises the repository in the code folder (`app/` for apps, `public/` otherwise) when needed, fetches the one branch and checks it out with `--force`, so tracked files match the commit and untracked ones (uploads, `.env`) stay; submodules follow. Git is installed on first use.

**Panel.** `site_git` holds the repository, branch and whether to deploy automatically; `site_deploys` ties each deploy job to its commit. Connecting checks the branch first. A deploy is a `site:<slug>` job: get the code, then the site's package steps (npm and its build, or pip, then a restart; Composer for PHP). The `automatic deploys` task checks each site every 2 minutes and deploys a new head once; a deploy records its commit when it starts, so a failing commit is not retried. Disconnecting deletes the key and keeps the code and the history; deleting the site removes both.

## Signed updates (`internal/updater`, `internal/release`)

The update server is a static TUF repository (see `docs/runbooks/update-server.md`):

- The root key is offline; targets, snapshot and timestamp keys belong to the pipeline.
- Panels pin the root from their install (`/etc/skpanel/update/root.json`) and follow signed root rotations.
- Each channel (`stable`, `beta`) has a signed manifest naming:
  - the latest version and its per-architecture tarballs
  - a minimum version
  - withdrawn versions

A run of `skpanel update auto`:

1. Refresh and verify metadata (signatures, thresholds, expiry, version monotonicity) and read the channel manifest.
2. Decide:
   - **Forced** (the current version is withdrawn or below the minimum): install now.
   - **Otherwise:** install only when auto-update is on, no version is pinned, and the time is inside the window.
3. Download the tarball; length and SHA-256 come from signed metadata.
4. Unpack it to `releases/<v>`, refusing links, absolute or `..` paths, and anything over 256 MB.
5. Check that `releases/<v>/skpanel version` prints the signed version.
6. Back up the database (`skpanel db backup`, VACUUM INTO, as the panel user).
7. Switch `current` atomically, install the release's unit files, `reset-failed`, and restart the agent and panel.
8. Wait up to 90 s for `/healthz` to report the new version with the agent reachable.
9. **If unhealthy:**
   1. Switch back.
   2. Stop the panel and restore the database backup.
   3. Restart and confirm the old version is healthy.
   4. Record the version as bad, so it is never retried.

Updater state lives in `/var/lib/skpanel/update/`:

- `status.json` (shown on the Updates page)
- the metadata cache
- the five newest database backups

Only one updater runs at a time (flock).

The panel reaches the updater through the agent:

- `update.status`
- `update.check` (runs `skpanel update check`)
- `update.apply` (starts `skpanel-update-now.service`, so the update survives the agent restarting)
- `update.set_policy` (writes `/etc/skpanel/update.json`)

## On-disk layout

| Path | Owner / mode | Contents |
|---|---|---|
| `/opt/skpanel/releases/<v>/skpanel` | root 0755 | Immutable releases (current and previous kept) |
| `/opt/skpanel/current` | symlink | Switched atomically (`ln -sfn` + `mv -T`) |
| `/etc/skpanel/config.toml` | root:skpanel 0640 | Config |
| `/etc/skpanel/tls/` | skpanel 0700 | Panel cert/key (key 0600) |
| `/var/lib/skpanel/state.db` | skpanel 0600 | State database (SQLite, WAL) |
| `/var/lib/skpanel/metrics.db` | skpanel 0600 | Metrics history (10 s / 1 min / 5 min / 1 h tiers) |
| `/var/lib/skpanel/secret.key` | skpanel 0600 | Key for secrets at rest |
| `/var/lib/skpanel/claim-token` | skpanel 0600 | Claim code until the server is claimed |
| `/var/log/skpanel/auth.log` | skpanel 0640 | Authentication failures, one line each (Fail2ban) |
| `/var/log/skpanel/audit.log` | skpanel 0640 | JSON-lines copy of the activity log |
| `/etc/update-motd.d/90-skpanel` | root 0755 | SSH login message: panel URL, claim code, cert fingerprint |
| `/etc/skpanel/update/root.json` | root 0644 | Pinned TUF root of trust |
| `/etc/skpanel/update.json` | root 0644 | Owner's update policy (auto, channel, window, pin) |
| `/var/lib/skpanel/update/` | root 0750 | Updater status, metadata cache, DB backups, lock |
| `/var/lib/skpanel/.initialized` | root 0644 | First boot done |
| `/var/lib/skpanel/acme-account.key` | skpanel 0600 | Let's Encrypt account key |
| `/var/lib/skpanel-geo/dbip-country-lite.mmdb` | root 0644 | DB-IP Lite country database for visitor stats (refreshed monthly) |
| `/etc/nginx/conf.d/skpanel.conf` | root 0644 | Panel log format, includes for the default server and site vhosts |
| `/etc/nginx/skpanel/` | root 0755 | `acme.conf`, `default.conf`, `sites/<slug>.conf` |
| `/etc/php/<v>/fpm/pool.d/skp-<slug>.conf` | root 0644 | Per-site PHP-FPM pool |
| `/etc/mysql/mariadb.conf.d/90-skpanel.cnf` | root 0644 | MariaDB sized for the server's memory, bound to 127.0.0.1 |
| `/var/www/skpanel-acme/` | root 0755 | HTTP-01 challenge webroot |
| `/etc/ssl/skpanel/<slug>/` | root 0700 | Site certificate chain and key (0600) |
| `/home/s_<slug>/` | root:s_<slug> 0750 | Site home: `public/`, `logs/`, `tmp/`, `sessions/` |
| `/etc/ssh/sshd_config.d/10-skpanel.conf` | root 0644 | SFTP chroot / shell / password rules for site users |
| `/etc/ssh/skpanel_keys/s_<slug>.keys` | root 0644 | Site user's authorized keys (panel-managed) |
| `/var/spool/cron/crontabs/s_<slug>` | s_<slug> | Site's crontab (generated by the panel) |
| `/etc/postfix/main.cf`, `/etc/postfix/skpanel_*` | root 0644 (login file 0600) | Website email: Postfix sends through the owner's email service |
| `/etc/skpanel-git/<slug>/` | root:s_<slug> 0750 | Site's deploy key (0640) and Git hosts it has met (`known_hosts`, 0660) |
