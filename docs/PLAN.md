# SeekaHost VPS Control Panel — Production Plan

> Working name: **skpanel**. It is used for binaries, paths and the system user, and can be renamed before the first release.

## 1. Context

SeekaHost sells VPS servers with the OS already installed. Today a customer who wants a control panel pays for a cPanel, Plesk or similar licence, or manages the server by hand over SSH. We want every VPS to **come with our own free panel already installed**. The customer opens `https://<server-ip>:8443`, proves they own the server ("claims" it), and manages that one server from the browser:

- monitoring
- websites
- one-click WordPress
- files
- databases
- cron jobs
- SSH/SFTP keys
- SSL
- firewall
- security
- backups

Hard constraints from the brief:

- **Fully self-contained.** The panel runs on the customer's VPS. It has no runtime dependency on SeekaHost, Virtualizor or WHMCS.
- **Only one piece of central infrastructure:** a small update server that delivers **signed** updates, with automatic **rollback**.
- **Target OS:** Ubuntu 22.04 LTS, 24.04 LTS and 26.04 LTS.
- **Smallest plan:** 2 vCPU / 4 GB RAM.
- **Users:** one owner/admin, plus optional site users with roles and a site scope.
- **Backend:** Go. The repo is empty (greenfield) on branch `claude/nifty-albattani-9ndggj`.

**Non-goals for v1:**

- email hosting (MX/IMAP)
- authoritative DNS hosting
- managing several servers from one panel
- reseller/WHM-style packages
- Docker app catalogue
- RHEL-family distros

The architecture leaves room for all of these later.

## Implementation status

| Phase | State |
|---|---|
| 0. Foundations | Done |
| 1a. Claim, owner account, 2FA, sessions, audit log, recovery CLI | Done |
| 1b. Signed updates with rollback, first boot, image prep, doctor, Packer template | Done (exercised on real Ubuntu VMs in CI) |
| Design system | Done: dark theme, `#2196F3` accent, 20px containers, tokens in `web/src/index.css` |
| First real VPS install (Ubuntu 24.04) | Done: install, claim, two-step login, recovery all verified by hand |
| 2. Monitoring | Done: metrics history (10 s → 1 h tiers, 2 years), live stream, logs viewer, alert rules, email/webhook/Slack/Discord/Telegram |
| 3. Web stack, sites and SSL | Done: one-click Nginx/PHP 8.1–8.4/MariaDB install, isolated sites, domains and www handling, PHP switching, Let's Encrypt with auto-renewal; verified with real Nginx/PHP-FPM and a local ACME CA in CI |
| 4. Files, databases, cron, SSH and users | Done: file manager with editor, MariaDB databases with import/export, cron jobs, SFTP/SSH access with keys, site-scoped panel users; verified with real MariaDB, cron and sshd, and in CI |
| 5. WordPress | Done: one-click install (own database, verified files, unique keys, server cron, HTTPS), toolkit (updates, integrity check, one-time wp-admin sign-in, admin password reset, maintenance mode, plugin auto-updates, removal); verified on real servers in CI |
| 6. Security | Done: UFW firewall with automatic undo of unconfirmed risky changes, Fail2ban (SSH, panel, WordPress, repeat offenders), server-wide SSH settings (root login, password login, port), security score with one-click fixes, automatic security updates, ClamAV malware scans (nightly, quarantine/restore/delete), recently changed PHP files; verified on real servers in CI |
| 7. Backups | Done: restic 0.18.1 (pinned, checksum-verified) to a local folder, S3-compatible storage or SFTP; plans with daily/weekly schedules and daily/weekly/monthly retention; every site's files and databases plus the panel's settings; restore everything, files, databases or chosen items, always after a safety backup; weekly repository checks; alerts on failure; verified on real servers in CI against a local folder, an S3-compatible server over HTTPS and an SFTP account |
| R. Real-server rollout | On hold until the update server exists (see below) |
| 8 | As planned in §5 |

Decisions taken while building, which differ from the design below:

- **Secret key location.** The key lives at `/var/lib/skpanel/secret.key`, not in `/etc/skpanel`. The sandboxed panel process cannot write `/etc`, so it creates the key itself.
- **Root-password claim.** The root agent verifies the password against `/etc/shadow` (yescrypt `$y$` and sha512crypt `$6$`/`$5$`):
  - Locked and key-only root accounts are detected, and the option is hidden for them.
  - Attempts are spaced out at the agent as well as rate-limited per client.
  - It can be switched off with `claim_with_root_password = false`.
- **Password policy.** At least 12 characters. The password is checked against 46,825 leaked passwords of 12+ characters from SecLists (embedded, MIT).
- **Sudo mode.** Sensitive account actions ask for the password again. The general 10-minute sudo window arrives with the first destructive features (site deletion, firewall, restore).
- **Database access.** Queries are hand-written on `database/sql` rather than generated with sqlc.
- **Releases are tarballs, not .deb.** The updater owns `/opt/skpanel`.
- **Update policy file.** The owner's update preferences live in `/etc/skpanel/update.json`, written by the agent. Infrastructure settings (URLs, paths) stay in `config.toml`.
- **Metrics without gopsutil.** The collector reads `/proc` and `statfs` directly; history lives in a separate `metrics.db` so heavy writes never contend with logins.
- **Live data as SSE, logs by polling.** Metrics stream over Server-Sent Events; the log viewer's live tail polls the journal with a cursor every 3 s, which is simpler and survives proxies.
- **Per-site stats deferred.** Per-site traffic and PHP-FPM pool stats are logged in a parseable format since Phase 3; the charts come with Phase 4.
- **Distro packages for the stack.** Nginx and MariaDB come from Ubuntu's own archive (security-supported by Canonical, no extra repositories). PHP versions Ubuntu does not ship come from the ondrej/php PPA, added only when such a version is chosen.
- **Packages install in a transient systemd unit.** The agent runs `apt-get` through `systemd-run`, so package scripts do not inherit the agent's sandbox and an install survives an agent restart. `needrestart` is suspended during installs.
- **Certificates with `x/crypto/acme`.** HTTP-01 through a shared, root-owned webroot that the agent writes; no lego, no extra dependencies. Before ordering, the panel publishes a test token and fetches it over HTTP for each name, the same check Let's Encrypt makes, so DNS mistakes fail fast with a clear message.
- **Desired-state site operations.** `site.apply` takes the full site spec and makes the server match it (create, rename domains, switch PHP, enable TLS), so retrying a failed change is the same call.
- **Streaming agent transport.** File transfers and database dumps travel over the agent socket as length-prefixed frames with a final status message, so a transfer that fails half-way is reported instead of looking complete.
- **File worker process.** File operations run in `skpanel fs-worker`, started by the agent with the site user's uid/gid; paths resolve with `openat2(RESOLVE_BENEATH)` from the site home. The agent never opens site files as root.
- **No phpMyAdmin yet.** Databases are managed in the panel (create, users, grants, import, export). A built-in SQL browser or phpMyAdmin single sign-on is deferred; most customers only need a database for an app's installer.
- **Database imports run unprivileged.** A temporary MariaDB user limited to the target database runs the SQL through a client process with the site user's identity, `--sandbox` and `--local-infile=0`.
- **MariaDB as root over the socket.** The agent uses Ubuntu's `unix_socket` root login; no database password is stored on disk.
- **No trash for deletes.** Deleting files asks for confirmation instead; backups (Phase 7) cover recovery.
- **WP-CLI pinned and verified.** WP-CLI 2.12.0 is downloaded from GitHub on first use and refused unless its SHA-512 matches the published value. It always runs as the site user with an allow-list of commands; passwords go to it on stdin (`--prompt`), never on the command line where other users could see them.
- **WordPress hardening by default.** Random table prefix, `DISALLOW_FILE_EDIT`, automatic minor core updates, `DISABLE_WP_CRON` with a real 5-minute server cron, pretty permalinks, and Nginx refuses to run PHP under `wp-content/uploads`.
- **One-click wp-admin sign-in.** A must-use plugin accepts a random token whose SHA-256 is stored in a WordPress option for 2 minutes; any attempt consumes it.
- **Staging copies deferred.** Clone-to-staging and push-to-live move to a later release.
- **Firewall rules live in UFW only.** The panel reads them with `ufw show added` and changes them with UFW commands, so rules added by hand show up too. Turning the firewall on first allows SSH, the panel and (with Nginx) ports 80/443. Turning it on and removing the only rule that keeps SSH or the panel reachable are commit-confirm changes: UFW's files are snapshotted and restored after 60 seconds unless the panel confirms, also across an agent restart. Ordinary rule changes apply at once.
- **Fail2ban bans stay out of UFW.** Bans use Fail2ban's default iptables/nftables action, so they never appear as, or disturb, firewall rules. A jail whose log does not exist yet stays off, because Fail2ban refuses to start with a missing log.
- **SSH settings in the panel's drop-in.** Server-wide `Port`, `PermitRootLogin` and `PasswordAuthentication` go at the top of `10-skpanel.conf` (read first, so they win). Switching root to keys only is refused while root has no key unless the owner confirms another way in. A port change opens the new port in the firewall first, restarts `ssh.socket` (Ubuntu 24.04) or `ssh.service`, and is rolled back if nothing listens on it.
- **Malware scans with `clamscan`, not `clamd`.** Scans run the command-line scanner as the site user at idle CPU/IO priority, so it holds memory only while scanning and reads only what the site could. The panel adds its own signatures (EICAR and common PHP backdoors) in `/usr/local/lib/skpanel/signatures`, so scans work before ClamAV's database has downloaded. Quarantine moves files through the site's file worker into root-only `/var/lib/skpanel/quarantine`.
- **No sudo mode for the firewall.** Commit-confirm protects against lock-out; the general sudo window is still to come.
- **Backups with restic, one snapshot per site.** Each site's snapshot holds its home folder (without `tmp`) and a plain SQL dump of each of its databases (`mariadb-dump --single-transaction`), tagged `site:<slug>`; the panel's own settings go into a separate `system` snapshot with a consistent copy of the panel database (`VACUUM INTO`). Retention runs per site (`forget --group-by tags`, always keeping the 3 newest besides the plan's daily/weekly/monthly counts); space is freed (`prune`) at most once a week.
- **Restores only into the same site.** The agent refuses a snapshot unless it carries the site's tag, so a site manager can never pull another site's files. Files are restored into a root-only folder inside the site's home; a whole-folder restore is swapped in by root while that folder is still sealed, chosen items are moved by the site's own file worker. Databases are emptied and reloaded through the same unprivileged import as uploads; their grants stay. Every restore first takes a safety backup to the same destination and stops if that fails.
- **Repository passwords stored, and shown once.** The panel keeps each destination's password (sealed with `secret.key`) so scheduled backups can run, shows it once when the destination is added and again on request (audited), and asks the owner to keep a copy off the server for disaster recovery (`docs/runbooks/disaster-recovery.md`).
- **Restore as a new site deferred.** Restoring a snapshot into a different site, and restoring the panel's own settings from the UI, come later; the runbook covers moving to a new server.
- **Site logs.** Nginx logs for each site live in `/var/log/nginx/skp-<site>.*`, not in the site's home, so a symlink in a home directory can never redirect a log file root opens.

## Phase R: real-server rollout (next)

Goal: the panel running on SeekaHost infrastructure end to end:

- signed releases built and published by a pipeline
- OS templates in Virtualizor
- a test fleet that installs and updates continuously

No new panel features are part of this phase. Phase 2 (monitoring) starts once R1–R3 are done.

| Step | Work | Exit criteria |
|---|---|---|
| R1. Update infrastructure | <ul><li>Pick the final update hostname</li><li>Static host + CDN</li><li>Key ceremony (`docs/runbooks/update-server.md`)</li><li>A release workflow: tag → `make dist` → sign → publish to `beta` (keys from secrets, root key never in CI)</li><li>The daily `refresh` job with alerting</li><li>Root renewal and key replacement in `skpanel-release` (done)</li></ul> | A tag produces a signed beta release; the timestamp never lapses |
| R2. Test fleet | <ul><li>3 disposable VPSes from the normal plans (Ubuntu 22.04, 24.04; arm64 if sold)</li><li>A self-hosted runner on one of them running `test/integration/run.sh` nightly</li><li>Each fleet server follows `beta` for update soak</li></ul> | A week of green nightly runs; every beta release installs on the fleet without rollback |
| R3. OS templates | <ul><li>Build the images with Packer (`image/README.md`)</li><li>Import them into Virtualizor with cloud-init</li><li>Verify the root password/SSH key injection, unique identity per VPS, and the claim with root password</li></ul> | Two VPSes from one template have different claim codes, certificates, machine ids and host keys |
| R4. Internal dogfood | 5–10 internal servers on `beta` for two weeks, with the manual checklist in `docs/runbooks/test-on-vps.md` | No data loss; all updates healthy; checklist passes |
| R5. Install path for existing customers | <ul><li>`install.sh` fetching the signed tarball (verifying it against the pinned root before running anything)</li><li>A KB article</li></ul> | An existing VPS can opt in with one command |

---

## 2. Architecture

```
 Browser ──HTTPS:8443──▶ skpanel-api  (user: skpanel, unprivileged)
                          │  • HTTP API + embedded React UI
                          │  • auth / sessions / RBAC / audit
                          │  • job queue, scheduler, metrics collector, alerting
                          │  • SQLite (state.db, metrics.db)
                          │
                          │ Unix socket /run/skpanel/agent.sock (SO_PEERCRED: only uid skpanel)
                          ▼
                        skpanel-agent (root, minimal)
                          │  • fixed allow-list of typed operations, NO arbitrary shell
                          │  • writes configs, manages users/services/ufw/certs/crontabs
                          │  • spawns fs-worker subprocesses that drop to a site's uid
                          ▼
                        Nginx · PHP-FPM 8.1–8.4 · MariaDB 11.4 · Redis · Fail2ban · UFW · ClamAV · restic

 skpanel-updater (root, systemd timer) ──HTTPS──▶ updates.seekahost.com (static TUF repo on CDN)
```

**Why this shape:**

- **Privilege separation.** The process facing the internet never runs as root. If an attacker finds a bug in the web layer, they reach only the agent's narrow, validated API, not a root shell.
- **One Go binary with subcommands:**
  - `skpanel serve`, `skpanel agent` and `skpanel update` run the three services.
  - CLI helpers: `skpanel claim-token`, `skpanel admin reset-password`, `skpanel 2fa disable`, `skpanel doctor` and `skpanel firewall allow-panel`.
  - One artifact to build, sign, ship and roll back.
- **SQLite with modernc.org/sqlite** (pure Go, no CGO). The binary stays static and there's no extra database server just for the panel. It runs in WAL mode, with a busy-timeout and a single writer goroutine.
- **SSE for live data** (metrics, job progress, log tail). It is simpler than WebSockets and passes through proxies. WebSocket is used only for the optional web terminal later.

### Tech stack

| Layer | Choice |
|---|---|
| HTTP | `go-chi/chi`, `net/http`, TLS 1.2+ only |
| DB access | Hand-written queries over `database/sql`; embedded SQL migrations applied by a small built-in runner |
| API contract | OpenAPI 3.1 spec in `api/openapi.yaml` → `oapi-codegen` (Go) + `openapi-typescript` (UI client) |
| Metrics | `shirou/gopsutil/v4`, `/proc`, systemd D-Bus (`coreos/go-systemd/v22/dbus`) |
| ACME / SSL | `go-acme/lego/v4` (native Go, no certbot) |
| Auth | `alexedwards/argon2id`, `pquerna/otp` (TOTP); `go-webauthn` (passkeys, phase 2) |
| Scheduling | `robfig/cron/v3` |
| Updates | `theupdateframework/go-tuf/v2` |
| Backups | `restic` (pinned and checksum-verified, shipped with the panel) |
| Frontend | React 18 + TypeScript + Vite, TanStack Query + Router, Tailwind + shadcn/ui, uPlot (charts), CodeMirror 6 (editor), embedded via `go:embed` |
| Tests | Go `testing` + `testify`, Go fuzzing, Playwright (E2E), VM integration harness |

### On-disk layout

```
/opt/skpanel/releases/<version>/skpanel     # immutable releases (last 3 kept)
/opt/skpanel/current -> releases/<version>  # atomic symlink switch
/etc/skpanel/                               # config.toml, tls/, templates overrides
/var/lib/skpanel/                           # state.db, secret.key (0600), claim-token, metrics.db, jobs/, backups of state.db
/var/log/skpanel/                           # panel.log, audit.log (mirror), auth.log (read by fail2ban)
/run/skpanel/agent.sock
/home/<siteuser>/                           # root:<siteuser> 0750 (chroot-safe)
    sites/<domain>/public/                  # docroot (siteuser-owned)
    logs/  tmp/  .ssh/authorized_keys
```

### Repository layout

```
cmd/skpanel/                main.go — subcommand dispatch
internal/api/               HTTP handlers (generated interfaces + impl), middleware
internal/auth/              passwords, TOTP, sessions, RBAC, CSRF, rate limiting
internal/audit/             hash-chained audit log
internal/agent/             root agent server + typed operation registry
internal/agentclient/       client used by api
internal/jobs/              persistent job queue, per-resource locks, progress events
internal/metrics/           collector, rollups, SSE broadcaster
internal/alerts/            rule engine, notifiers (SMTP, webhook, Slack/Discord/Telegram)
internal/stack/             nginx, phpfpm, mariadb, redis managers + templates
internal/sites/             site lifecycle, domains, isolation
internal/ssl/               lego wrapper, renewals, panel cert
internal/apps/              one-click app framework; apps/wordpress
internal/files/             fs-worker, openat2-safe paths, upload/zip
internal/db/                MariaDB provisioning, dump/import, phpMyAdmin SSO
internal/cron/  internal/sshkeys/
internal/security/          ufw, fail2ban, score, malware (clamav + wp checksums)
internal/backup/            restic wrapper, schedules, restore
internal/updater/           TUF client, stage/switch/healthcheck/rollback
internal/store/             SQLite open + migrations
web/                        React app
packaging/                  systemd units, install.sh, firstboot (release = tarball, not .deb: the updater owns /opt/skpanel)
image/                      Packer template to build the Virtualizor OS template
release/                    TUF repo tooling, signing scripts (keys NOT in repo)
test/integration/  test/e2e/
docs/                       architecture, threat model, runbooks
```

---

## 3. Feature design

### 3.1 Provisioning, first boot and claim flow

1. **Image build** (`image/`, Packer + QEMU):
   - Start from stock Ubuntu.
   - Install the stack with `packaging/install.sh --image-mode`.
   - Run `skpanel image-prep`. It removes the TLS key, DB, secrets, machine-id, SSH host keys and logs, so no secrets are baked into the template.
   - Export it as a Virtualizor OS template.
2. **First boot** (`skpanel-firstboot.service`, `ConditionPathExists=!/var/lib/skpanel/.initialized`). It generates:
   - `secret.key`
   - a self-signed TLS cert for the IP (SAN = public IPs)
   - the MariaDB panel credentials
   - a **claim token** (128-bit random, base32, valid 7 days and regenerable)

   It also auto-tunes MariaDB, PHP-FPM and the swap file for the detected RAM.
3. **How the customer gets the token.** This needs no WHMCS/Virtualizor integration. The token is shown:
   - in the MOTD on SSH login
   - in `/root/skpanel-claim.txt`
   - on the VNC console (`/etc/issue`)
   - by `skpanel claim-token`

   Alternative proof: the **root password** they already got in the welcome email, checked through PAM. It is rate-limited and works only while the panel is unclaimed. The admin can switch this option off.
4. **Claim page** (any URL redirects there while unclaimed):
   - Enter the token (or root password).
   - Create the owner account (email, password with zxcvbn strength ≥ 3).
   - **Set up TOTP, which is mandatory for the owner.** Then save recovery codes.
   - Optionally set a panel hostname and get a Let's Encrypt cert for it.

   After the claim, the claim endpoints are disabled for good and the action is audited.
5. **Unclaimed hardening:**
   - Only the claim endpoints respond.
   - Login attempts are rate-limited per IP.
   - The self-signed cert's fingerprint is printed in the MOTD so the customer can check it.

### 3.2 Auth, 2FA, sessions, RBAC, audit

- **Passwords:** argon2id with m=64 MB, t=3, p=2. Breached-password check is offline (bundled top-100k list).
- **2FA:**
  - TOTP, mandatory for owner/admin roles and optional for others (admin can enforce it).
  - 10 single-use recovery codes, stored hashed.
  - Passkeys/WebAuthn in phase 2.
- **Sessions:**
  - Server-side table holding a random 256-bit opaque token, stored as a SHA-256 hash.
  - Cookie: `__Host-skp_session` with Secure, HttpOnly and SameSite=Strict.
  - Idle timeout 30 min, absolute timeout 12 h. Shown with device, IP and last seen, and revocable.
  - Sessions rotate on login and on privilege change.
- **Sudo mode:** destructive or sensitive actions ask for the password/TOTP again, which then holds for 10 min. Examples: deleting a site, firewall changes, restore, changing users, turning off 2FA.
- **CSRF:** SameSite=Strict, plus a per-session token in an `X-CSRF-Token` header on every state-changing request, plus an Origin check.
- **Brute force:**
  - Exponential backoff per account and per IP.
  - Failed logins are written to `/var/log/skpanel/auth.log`, and a Fail2ban jail bans repeat offenders at the firewall.
  - Optional allow-list of IPs for the panel.
- **RBAC.** Roles:
  - `owner` (one, cannot be deleted)
  - `admin`
  - `site_manager` (limited to assigned sites: files, DBs, cron, keys, WP and backups of those sites)
  - `viewer` (read-only)

  Middleware enforces `permission × site scope` on every route, and handlers check again before calling the agent.
- **Audit log:**
  - Append-only table holding actor, role, IP, UA, action, target, parameters (secrets redacted), result and duration.
  - Each row stores `hash = SHA256(prev_hash || row)` so tampering shows. It is mirrored as JSON lines to `/var/log/skpanel/audit.log`.
  - UI shows filters and CSV/JSON export. Retention is 365 days by default.
- **Recovery** with root over SSH/VNC: `skpanel admin reset-password`, `skpanel 2fa disable --user X`, `skpanel firewall allow-panel`.

### 3.3 Server overview, monitoring, logs, alerts

- **Collector** runs every 10 s and records:
  - CPU (total and per core, steal, iowait) and load
  - memory and swap
  - disk usage per mount and inodes
  - disk I/O
  - network per interface (bytes, packets, errors)
  - process count and top processes
  - uptime and pending reboot
- **Retention:** raw for 48 h, 1-minute rollups for 14 d, 5-minute for 90 d, 1-hour for 2 y. Rollups run in a background job in `metrics.db`, separate from the state DB.
- **Live view:** SSE stream `/api/v1/metrics/live`. **History:** `/api/v1/metrics?series=…&range=…` with auto-picked resolution. uPlot charts.
- **Services panel:**
  - Status from systemd D-Bus for nginx, php*-fpm, mariadb, redis, fail2ban, ssh, cron, ufw and clamav.
  - Start, stop, restart and reload go through the agent allow-list. Last N journal lines are shown.
- **Per-site stats:**
  - Requests, bandwidth and status codes, parsed from Nginx JSON access logs, which use a custom `log_format`.
  - PHP-FPM pool status (active/idle processes, slow requests).
  - Disk usage per site.
- **Logs viewer:**
  - Sources: journald (`journalctl -o json` via the agent, filtered by unit, priority and time), Nginx access/error per site, PHP error and slow logs, MariaDB error log, panel logs and auth logs.
  - Search, plus live tail over SSE.
- **Alerts:**
  - The rule engine moves each rule through pending → firing → resolved, with a duration threshold and dedupe.
  - Default rules: CPU > 90% for 10 min, RAM > 90%, disk > 85/95%, inode > 90%, service down, SSL expires in < 14 d, backup failed, login from a new IP, malware found, security updates pending > 7 d.
  - Channels (configured by the customer): SMTP email, webhook, Slack, Discord and Telegram, plus in-panel notifications.

### 3.4 Managed web stack and isolated sites

- **Stack installed at image build:**
  - Nginx mainline from nginx.org.
  - PHP 8.1–8.4 from the `ondrej/php` PPA. Per-site version, chosen from the installed ones; extra versions install on demand.
  - MariaDB 11.4 LTS from the official repo.
  - Redis, plus wp-cli (checksum-verified).
- **Site isolation model:**
  - One Linux user per site (`s_<slug>`) with home `/home/<siteuser>` owned `root:<siteuser>` 0750. That ownership is chroot-compatible for SFTP.
  - `www-data` is added to the site's group so Nginx can read static files.
  - A dedicated PHP-FPM pool runs as the site user, with:
    - socket 0660
    - `pm = ondemand`, with limits tuned to RAM
    - per-site `open_basedir`, `upload_tmp_dir` and `session.save_path`
    - a hardened `disable_functions` preset that can be relaxed per site
  - Per-site Nginx and PHP logs. Optional per-site systemd slice CPU/memory limits in phase 2.
- **Domains and vhosts:**
  - Primary domain plus aliases, and www ↔ apex redirect.
  - Redirect rules, custom Nginx snippet (validated with `nginx -t`), and HTTP basic auth per path.
  - Vhost types: PHP, static, reverse proxy (for Node/Python apps).
- **Safe config writes** (all done in the agent):
  1. Render the Go `text/template`.
  2. Write to a temp file.
  3. Run `nginx -t` or `php-fpm -t`.
  4. Atomically rename into place, keeping the previous version.
  5. Reload.

  If any step fails, restore the old file and reload again. A per-site lock prevents concurrent edits. Template versions are tracked so panel updates can re-render untouched configs and show a diff for customised ones.
- **Let's Encrypt:**
  - lego with HTTP-01 via a shared `/.well-known/acme-challenge` location.
  - Before ordering, a pre-flight check confirms the domain's A/AAAA record points to this server.
  - Auto-renew 30 days before expiry with backoff. Rate-limit awareness, using the staging CA for retries.
  - DNS-01 with Cloudflare and other providers via lego for wildcards (phase 2).
  - Custom certificate upload.
  - The panel's own cert can be LE on a hostname, or an LE IP-address cert if the account/profile supports it, falling back to self-signed.
- **Security defaults:** HTTPS redirect after issuing, HSTS (opt-in), TLS 1.2/1.3 Mozilla "intermediate" profile, gzip/brotli, security headers, rate-limit zones for `wp-login.php`/`xmlrpc.php`.

### 3.5 One-click apps (WordPress first)

- **App framework.** An app is a Go `Installer` interface with these steps:
  1. `Validate`
  2. `Provision` (site + DB)
  3. `Fetch` (pinned URL + checksum or official API)
  4. `Configure`
  5. `PostInstall`
  6. `HealthCheck`

  It also carries a manifest: name, version source, requirements and Nginx template. Install runs as a persistent job with step-by-step progress, and rolls back if a step fails (removes site, DB and user).
- **WordPress install, run as the site user via wp-cli:**
  - `core download` (verified)
  - `config create` (unique salts, DB over localhost socket, `DISALLOW_FILE_EDIT` optional)
  - `core install` (admin user and generated password shown once)
  - WP Nginx rules, correct permissions, optional Redis object cache, optional LE cert.
- **WordPress toolkit (lite):**
  - list and update core, plugins and themes
  - auto-update policy
  - `wp core verify-checksums`
  - maintenance mode, reset admin password, one-click admin login (temporary token)
  - change domain (search-replace)
  - **staging clone** (copy files + DB + search-replace) and push-to-live (phase 2)
- **Later apps:** Laravel, static/HTML, Node.js (systemd service + reverse proxy), Joomla, Drupal, Ghost.

### 3.6 File manager

- The API streams to an **fs-worker** subprocess that the agent starts with `SysProcAttr.Credential` set to the site uid/gid. Every file operation therefore runs with the site user's own permissions, never as root.
- **Path safety:**
  - Every path is opened with `openat2(RESOLVE_BENEATH | RESOLVE_NO_MAGICLINKS)` from the site root (`golang.org/x/sys/unix`, kernel ≥ 5.6, fine on Ubuntu 22.04's 5.15). This blocks `..` and symlink escapes.
  - The path layer is fuzz-tested.
- **Features:**
  - tree and list view, sorting and search
  - upload (chunked and resumable, configurable size limit), download, folder download as zip
  - create, rename, move, copy, delete-to-trash (`.trash` with restore)
  - chmod (no chown outside the site user)
  - extract zip/tar.gz with zip-slip and zip-bomb limits; compress
  - CodeMirror editor with syntax highlighting, conflict detection (mtime/etag) and a size cap
- `site_manager` users see only their sites. The owner can also browse `/` read-only (write needs sudo mode).

### 3.7 Database manager

- **Panel access to MariaDB:** root uses `unix_socket` auth. The panel uses its own admin account, whose credentials sit in a root-only file read only by the agent.
- **Per site:** create and delete databases and users, grant per DB, reset password, show size and table count.
- **Import/export:**
  - Export streams `mariadb-dump --single-transaction | gzip` straight to the browser.
  - Import accepts .sql/.sql.gz uploads and runs as a job with progress.
- **Remote access toggle:** switches the `bind-address` and adds a UFW rule limited to the IPs the customer lists, with a warning.
- **SQL browser:** phpMyAdmin is bundled, runs on an internal 127.0.0.1 vhost, and is reverse-proxied by the panel under `/pma/`. It uses **signon SSO**: a one-time token maps to a DB user for that site, so phpMyAdmin is never exposed on its own.
- **Auto-tuning:** buffer pool, connections and logs are sized for 4 GB / 8 GB / 16 GB+.

### 3.8 Cron jobs

- Each site's crontab is generated entirely from the DB and installed through the agent with `crontab -u <siteuser> -`. Jobs run as the site user and never as root. Server-level root jobs are owner-only and need sudo mode.
- UI provides presets (WP-cron, Laravel scheduler), schedule validation (`robfig/cron` parser) and a human-readable preview.
- Output goes to `logs/cron/<job>.log` with rotation. Also: "Run now", last run status and exit code.

### 3.9 SSH and SFTP keys per site

- **Access mode per site:**
  - *SFTP-only* (default): `Match Group skp-sftp` with `ChrootDirectory %h` and `ForceCommand internal-sftp`.
  - *SSH + SFTP*: bash shell inside the site user.
- **Keys:**
  - Added by pasting or uploading. ed25519 and ecdsa are allowed; RSA must be ≥ 3072 bits.
  - The fingerprint and an optional comment/label are shown, and the last-used time is parsed from the auth log.
  - Revoking a key removes it at once.
- Password login for SFTP is off by default and can be enabled per site with a generated strong password.
- **Server-level SSH hardening panel:** disable root password login, change port (with firewall co-update), see active sessions.

### 3.10 Security: firewall, Fail2ban, score, malware

- **Firewall (UFW, Ubuntu's default):**
  - Allow/deny by port, protocol and source IP/CIDR, with presets (web, SSH, panel, MariaDB remote).
  - **Anti-lockout:** SSH and panel ports can't be removed without a confirmation. Every change runs as *apply → 60 s auto-revert unless confirmed from a new request*, the same commit-confirm idea routers use.
- **Fail2ban:**
  - Jails: sshd, nginx-http-auth, nginx-limit-req, wordpress (wp-login/xmlrpc via an Nginx log filter), skpanel (panel auth log), and recidive.
  - UI shows jail status and banned IPs, with unban and a whitelist. Settings: ban time, find time, max retry.
- **Security score (0–100)** is a weighted set of checks. Each check has a description, a severity and, where safe, a one-click fix:
  - SSH password/root login disabled
  - firewall active
  - Fail2ban active
  - unattended security upgrades on
  - no pending security updates
  - owner 2FA on
  - no reboot pending
  - no EOL PHP versions in use
  - all SSL certs valid > 14 d
  - WordPress core/plugins up to date and checksums pass
  - no world-writable files in docroots
  - MariaDB not publicly exposed
  - backups configured and the last one succeeded
  - no unexpected listening ports
- **Malware scan:**
  - ClamAV, with freshclam updates plus extra web-malware signatures (e.g. Linux Malware Detect / community YARA sets that convert to ClamAV format).
  - Scans run on demand and on a schedule (nightly per site, under `nice`/`ionice`).
  - Plus WordPress core checksum verification and a "recently modified PHP files" report.
  - Findings can be quarantined (moved to a root-only area, restorable), deleted or ignored.
  - `clamd` starts only for the length of a scan, so it doesn't hold about 1 GB of RAM all the time.

### 3.11 Scheduled backups and restore

- **Engine: restic.** It deduplicates, encrypts by default, and supports local, S3-compatible, SFTP, Backblaze B2 and rclone targets.
- **What gets backed up:**
  - Per-site: files plus `mariadb-dump --single-transaction` of each linked DB, written to a temp dir inside the snapshot.
  - Panel/system config: `/etc/skpanel` and a consistent `state.db` copy via `VACUUM INTO`, plus Nginx, PHP and site user metadata.
- **Destinations:**
  - Local (warns that this is the same disk).
  - The customer's own S3/B2/SFTP. A future SeekaHost offsite backup add-on can plug in here as just another S3 target.
- **Policies:**
  - Cron-style schedule and retention (`--keep-daily 7 --keep-weekly 4 --keep-monthly 6`).
  - Weekly `restic check --read-data-subset=5%`, with alerts on failure.
  - The repo password is generated, shown once and offered for download. **There is an explicit warning that backups can't be recovered if it is lost.** It is stored encrypted with `secret.key`.
- **Restore options:**
  - full site
  - files only
  - DB only
  - a single file or folder (browse snapshot with `restic ls`)
  - **restore as a new site** (clone)

  Before any restore, a snapshot of the current state is taken automatically. Every restore is a job with progress and is audited.
- **Disaster recovery:** a fresh VPS can import a restic repo plus a config snapshot and rebuild all sites (`skpanel restore-server`).

### 3.12 Signed automatic updates with rollback

- **Update server** is just a static TUF repository (`targets/`, `snapshot`, `timestamp`, `root`) on object storage + CDN. There is no app server to run or secure. Channels: `stable`, `beta`.
- **Keys:**
  - The TUF root key is offline (hardware token, 2-of-3 threshold). Targets/snapshot keys sit in CI (KMS/HSM-backed). Timestamp is re-signed daily.
  - This protects against tampered binaries, rollback/freeze attacks and a compromised CDN.
- **Release pipeline** (GitHub Actions):
  1. Reproducible `go build` with `-trimpath`.
  2. SBOM (syft), `govulncheck`, sign.
  3. Publish to `beta`.
  4. Promote to `stable` after soak.
- **Updater flow on the VPS:**
  - Runs on a daily systemd timer with random jitter, inside the customer's maintenance window. Manual "check now" is also available.
  1. TUF refresh: verify signatures, expiry and version monotonicity.
  2. Download the target and verify its hash.
  3. Unpack to `/opt/skpanel/releases/<v>/`.
  4. Back up the DB with `VACUUM INTO /var/lib/skpanel/backups/state-<v>.db`.
  5. Run `skpanel migrate --dry-run`.
  6. Switch the `current` symlink atomically and restart `skpanel-agent` + `skpanel-api`.
  7. **Health gate:** within 90 s, `/healthz` must be OK, an agent ping must succeed, migrations must be applied and the UI must load.
  8. **If the gate fails:** switch the symlink back, restore the DB backup, restart, log and alert, and mark the version bad locally so it isn't retried.
- **Migration rule:** expand/contract only, so release N−1 can run on N's schema. This lets binary rollback usually skip the DB restore.
- **Remote kill-switch:** TUF custom metadata can mark a version `revoked` or `min_version`, forcing an upgrade or rollback.
- **Admin controls:** auto-update on/off, channel, maintenance window, pin a version, view the changelog.
- **Template migrations** run after the switch: untouched generated configs are re-rendered, customised ones are flagged with a diff.
- **OS and stack packages** (Nginx, PHP, MariaDB, kernel) stay with apt: unattended-upgrades for security, and the panel shows pending updates with a one-click "upgrade all".
- **No telemetry by default.** The updater only downloads. An opt-in anonymous version ping can come later.

---

## 4. Cross-cutting production concerns

- **Jobs:** every long or system-changing operation is a persisted job (`jobs` table + per-resource lock). Its progress events stream over SSE. On restart, jobs left in `running` are marked `interrupted`, and idempotent steps resume.
- **Agent operation contract:**
  - Each op is a Go struct with strict validation (domain regex/IDNA, username `^s_[a-z0-9]{1,24}$`, paths through openat2, port ranges).
  - Commands run with `exec.Command(argv...)`, never `sh -c`.
  - Every op is logged, with timeouts and context cancellation.
- **Web security:**
  - Strict CSP (no inline script), HSTS once a trusted cert exists, X-Frame-Options DENY.
  - Request size limits and JSON schema validation.
  - Output encoding handled by React. No `dangerouslySetInnerHTML`.
- **Secrets at rest:** SMTP, S3, DNS-API and restic passwords are encrypted with XChaCha20-Poly1305 using `/var/lib/skpanel/secret.key`.
- **Resource budget (4 GB baseline):**
  - Panel under 100 MB RSS.
  - MariaDB buffer pool about 25% of RAM.
  - PHP-FPM ondemand; ClamAV runs only during scans.
  - 2 GB swap file created if none exists.
- **Observability of the panel itself:** structured JSON logs (`log/slog`), `skpanel doctor` (checks stack health, configs, ports, cert, disk, DNS), and a downloadable support bundle (redacted) customers can send to SeekaHost support.
- **i18n-ready UI** (English first), accessible (WCAG AA), responsive, dark/light themes.
- **Licensing:** confirm the distribution terms for the bundled pieces (restic BSD, lego MIT, phpMyAdmin GPL as a separate program, ClamAV via apt) and decide the panel's own licence.

---

## 5. Delivery phases

Rough durations assume 3–4 engineers (2 Go, 1 frontend, 0.5 QA/DevOps). **The updater ships in Phase 1**, because no customer server should ever ship without a working update path.

| Phase | Scope | Exit criteria |
|---|---|---|
| **0. Foundations** (2 wk) | Monorepo, Go module, CI (lint, vet, gosec, govulncheck, tests), OpenAPI skeleton, React shell embedded in the binary, systemd units, agent socket + sample ops, release tarballs, `install.sh`, Ubuntu 22.04/24.04 VM test harness | `install.sh` on a clean VM gives a reachable HTTPS panel; CI green |
| **1. Updates + claim + auth** (3 wk) | TUF repo tooling + staging update server, updater with health gate/rollback, firstboot, claim flow, owner account, TOTP + recovery codes, sessions, CSRF, rate limits, audit log, recovery CLI, Packer image | Fresh image → claim → 2FA login; N→N+1 update works; a broken release auto-rolls back |
| **2. Monitoring** (3 wk) | Collector, rollups, live + historical charts, services panel, logs viewer + tail, alert engine + email/webhook/Slack/Discord/Telegram | Dashboard matches `top`/`df` within tolerance; alerts fire and resolve in tests |
| **3. Web stack + sites + SSL** (4 wk) | Stack install/tuning, site users/pools/vhosts, domains/aliases/redirects, safe config writer, lego HTTP-01 + renewals, panel hostname cert, PHP version switch | Create 20 sites; each isolated (cross-site read test fails as expected); certs issued against Pebble and LE staging |
| **4. Files, DB, cron, SSH** (4 wk) | fs-worker + openat2, file manager UI, uploads/zip, DB provisioning, import/export, phpMyAdmin SSO, cron manager, SFTP chroot + keys, sub-users + RBAC | Fuzzing finds no path escape; site_manager can't reach other sites; SFTP chroot verified |
| **5. WordPress** (3 wk) | App framework, WP installer, WP toolkit (updates, checksums, login, domain change), staging clone (stretch) | WP install < 90 s on 2 vCPU/4 GB; loads over HTTPS; toolkit actions work |
| **6. Security** (3 wk) | UFW with commit-confirm, Fail2ban jails + UI, security score + fixes, ClamAV + signatures + quarantine, SSH hardening | Lockout tests pass; EICAR + sample webshells detected; score updates after fixes |
| **7. Backups** (3 wk) | restic integration, destinations, schedules, retention, checks, all restore modes, restore-as-new, server DR import | Backup → delete site → restore → identical content hash and working WP |
| **8. Hardening + beta** (4 wk) | Threat model review, external pentest, load/soak tests, docs + KB, support bundle, beta with ~20–50 internal/friendly customers on the `beta` channel | No open high/critical findings; 30-day beta with no data-loss incidents; rollback exercised in production |
| **GA** | Promote to `stable`; new VPS orders ship with the panel image; `install.sh` for existing customers | — |

---

## 6. Key data model (SQLite `state.db`)

- **Access:** `users` (role, totp_secret_enc, …), `user_site_scopes`, `sessions`, `recovery_codes`, `audit_log` (prev_hash, hash).
- **Sites:** `sites` (slug, system_user, php_version, type, template_version, config_hash), `domains`, `certificates`.
- **Site resources:** `databases`, `db_users`, `cron_jobs`, `ssh_keys`, `apps` (type, version, site_id).
- **Operations:** `jobs`, `job_events`, `alert_rules`, `alert_events`, `notifiers`.
- **Backups and security:** `backup_destinations`, `backup_policies`, `backup_runs`, `firewall_rules`, `security_findings`, `scan_runs`.
- **Panel:** `settings`, `update_history`.

---

## 7. Verification strategy

- **Unit tests:** every package; table-driven validation tests for every agent op; template golden files for Nginx/PHP-FPM configs (also checked with `nginx -t` in CI containers).
- **Fuzzing:** path resolution, zip extraction, domain/username validators, cron parser input, config template inputs.
- **Integration (real VMs, not containers).** CI boots Ubuntu 22.04 and 24.04 VMs (QEMU/LXD on a self-hosted runner, ideally a SeekaHost VPS), installs the build and runs suites:
  - site isolation (site A's PHP can't read site B)
  - SFTP chroot
  - UFW commit-confirm auto-revert
  - Fail2ban bans after N failed panel logins
  - ACME against **Pebble** (local test CA)
  - restic backup/restore round-trip
  - ClamAV EICAR detection
- **E2E (Playwright)** against a VM: claim → set up TOTP → login → create site → issue cert → install WordPress → load homepage over HTTPS → schedule backup → delete site → restore → verify → check audit log entries.
- **Update tests:**
  - publish N+1 to the staging TUF repo → auto-update succeeds
  - publish a deliberately broken N+2 (fails health check) → automatic rollback to N+1 with DB intact
  - tampered binary / expired metadata / older version → rejected
  - power loss mid-update (kill -9 at each step) → system recovers to a consistent version
- **Security:** gosec, govulncheck, semgrep, `npm audit`, ZAP baseline scan on the UI, and an external pentest before GA.
- **Performance:** panel idle RSS under 100 MB; dashboard API p95 < 100 ms; 50 sites on a 4 GB VPS stays responsive.

---

## 8. First implementation steps after approval

1. Commit this plan as `docs/PLAN.md`, plus `docs/architecture.md` and a threat-model stub.
2. Phase 0 scaffolding:
   - Go module and `cmd/skpanel` with `serve`/`agent`/`version` subcommands (`update` lands with the updater in Phase 1).
   - chi server with self-signed TLS.
   - Agent socket with SO_PEERCRED check and a typed op registry (ping, service status, service restart).
   - Vite React shell embedded via `go:embed`.
   - systemd units, release tarballs, `install.sh`, Makefile, and a GitHub Actions CI workflow.
3. Commit and push to `claude/nifty-albattani-9ndggj`. Later phases follow the table above, each as its own reviewed PR.
