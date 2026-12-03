# skpanel — VPS control panel

A free, self-hosted control panel that ships pre-installed on every SeekaHost VPS. The customer opens `https://<server-ip>:8443`, claims the server, and manages it from the browser:

- monitoring
- websites and one-click WordPress
- firewall, Fail2ban, SSH hardening and malware scans
- scheduled backups with one-click restore
- files, databases and cron
- SSH/SFTP keys
- SSL, firewall and backups

The panel runs entirely on the customer's server. It needs no SeekaHost, Virtualizor or WHMCS connection; the only central service is a static update server for signed releases.

- **Plan and roadmap:** [docs/PLAN.md](docs/PLAN.md)
- **How it fits together:** [docs/architecture.md](docs/architecture.md)
- **Security model:** [docs/threat-model.md](docs/threat-model.md)

## Status

**Phases 0, 1 and 2 are done**, and the panel has been installed and verified on a real Ubuntu 24.04 VPS. Next: the web stack (Phase 3) and the update infrastructure (Phase R) — see [docs/PLAN.md](docs/PLAN.md).

- **Claim:** with the one-time claim code (shown in the SSH login message and by `sudo skpanel claim-token`) or with the server's root password.
- **Owner account:** argon2id password checked against 46k leaked passwords, mandatory two-step login (TOTP) and 10 recovery codes.
- **Sessions:** server-side `__Host-` SameSite=Strict cookies, CSRF + Origin + JSON-only checks, idle/absolute timeouts, signed-in device list.
- **Brute-force protection:** per-IP limits (IPv6 by /64), account lockout, Fail2ban-ready `auth.log`.
- **Activity log:** hash-chained, with a verify button.
- **Signed automatic updates:**
  - TUF-verified against a pinned root.
  - Health-gated, rolling back with a database restore on failure.
  - Withdrawn versions are force-upgraded.
  - Update window, channel and auto setting come from the Updates page.
- **Server image support:** `skpanel firstboot`, `skpanel image-prep` and a Packer template for Virtualizor OS templates.
- **`skpanel doctor`** health check, plus recovery commands for the root shell.
- **Monitoring:** CPU, memory, swap, disk space and inodes per filesystem, disk I/O, network and load, collected every 10 s and kept for 2 years (downsampled); live updates; charts from 1 hour to 1 year.
- **Logs viewer:** system journal for allow-listed services and the panel, with level, time and text filters and live tail; panel sign-in failures.
- **Alerts:** default rules for CPU, memory, swap, disk, inodes and stopped services, with a waiting time and a resolve margin; email, webhook, Slack, Discord and Telegram channels (secrets encrypted); bell with active count.
- **Websites:**
  - One-click web stack: Nginx, PHP 8.1–8.4 (several side by side) and MariaDB.
  - Each site gets its own system user, PHP-FPM pool, folder and logs; sites cannot read each other's files.
  - Extra domains, www ↔ apex redirects, PHP version switch without downtime.
  - PHP settings per site: memory limit, upload size, execution time, input vars, error display.
  - Free Let's Encrypt certificates with a DNS check first, HTTPS redirect and automatic renewal, or your own certificate (checked for key, dates, names and browser trust before it is installed).
  - Every config change is tested (`nginx -t`, `php-fpm -t`) and rolled back if rejected; progress shows live.
- **Per-site tools:**
  - File manager: upload with progress and drag and drop, code editor, zip/unzip, move, copy, permissions, folder download. Runs as the site user, locked to its folder.
  - Databases: create databases and users with generated passwords, choose access, import `.sql`/`.sql.gz`, export.
  - Cron jobs: presets, live schedule preview, run now with output, last-run log.
  - SSH/SFTP: SFTP locked to the site's folder or a shell as the site user, SSH keys, optional password.
  - Disk usage per site: files, databases and backups, with the largest folders and files and a year of history; measured every 6 hours as the site's own user, and an alert when a site grows fast.
  - Visitor stats from the site's own web server log (no tracking code, no addresses kept): visitors, page views, top pages, referrers, countries, missing pages, answers and data sent; today, 7 days, 30 days and 12 months.
- **One-click WordPress:** installs with its own database, verified files and hardened defaults; updates for core, plugins and themes; file integrity check; one-click wp-admin sign-in; admin password reset; maintenance mode; plugin auto-updates; automatic switch to HTTPS.
- **Security:**
  - Security score (0–100) with one-click fixes.
  - Firewall (UFW): SSH and the panel always stay reachable; turning it on is undone automatically unless you confirm within 60 seconds.
  - Fail2ban bans addresses that keep failing to log in to SSH, the panel or WordPress; unban and a never-ban list in the panel.
  - SSH settings: root keys only, password login, port change.
  - Automatic security updates and one-click "install updates".
  - Malware scans with ClamAV plus the panel's own web-malware signatures: on demand and nightly, quarantine, restore, delete, ignore; recently changed PHP files.
- **Backups:** encrypted, deduplicated restic backups of every website (files and databases) and the panel's settings, to this server, S3-compatible storage or SFTP; daily or weekly plans with retention; restore everything, only files, only databases or chosen files, always after an automatic safety backup; weekly integrity checks and alerts on failure.
- **Panel users:** admins, site managers and viewers, each limited to chosen sites; temporary passwords that must be changed at first sign-in.
- **Dark UI** built on design tokens (`#2196F3` accent, 20px containers).

Every push installs the panel on real Ubuntu 22.04 and 24.04 VMs in CI and runs claim, sign-in, service control, web stack install, site isolation, certificates (against a local ACME server), databases, cron, file manager, SFTP chroot, site-scoped users, WordPress, firewall with automatic undo, Fail2ban, SSH port change, malware detection and quarantine, backup and restore, update, rollback and forced-upgrade checks (`test/integration/run.sh`).

## Layout

```
cmd/skpanel/          single binary: serve | agent | update | doctor | firstboot | image-prep | claim-token | admin | db | version
cmd/skpanel-release/  update repository tool: init, publish, timestamp (never shipped to servers)
internal/updater/     TUF client, staging, health gate, rollback, policy
internal/release/     channel manifest, semver, repository signing
internal/doctor/      health checks for `skpanel doctor`
internal/metrics/     /proc collector, metrics.db tiers and rollups, live fan-out
internal/alerts/      alert rules engine, history, notification channels
internal/stack/       site validation, paths and Nginx/PHP-FPM templates (pure)
internal/sites/       site lifecycle, Let's Encrypt (HTTP-01), renewals
internal/jobs/        background jobs with persisted steps and log
internal/fsworker/    file operations inside a site home (openat2, runs as the site user)
internal/cron/        crontab schedule parser, next runs, descriptions
internal/sshkeys/     SSH public key validation
internal/backup/      backup destinations, plans, runs, restores (panel side)
internal/security/    security score, malware scans and findings (panel side)
internal/auth/        passwords, TOTP, recovery codes, claim, login, sessions, rate limits
internal/audit/       hash-chained activity log
internal/store/       SQLite state database and migrations
internal/secretbox/   encryption of secrets at rest
internal/agent/       root agent: socket server, peer-cred check, typed op registry, ops
internal/agentproto/  wire contract shared by agent and API
internal/agentclient/ API-side agent client
internal/api/         HTTP API, security middleware, embedded SPA handler
internal/config/      /etc/skpanel/config.toml
internal/sysinfo/     host facts from /proc
internal/tlsutil/     self-signed panel certificate
web/                  React + TypeScript + Vite UI, embedded via go:embed
packaging/            install.sh, systemd units (panel, agent, updater, first boot), SSH login message
image/                Packer template for the Virtualizor OS image
test/integration/     real-server test (CI runs it on Ubuntu 22.04 and 24.04 VMs)
scripts/              install a build on a disposable test VPS
docs/runbooks/        testing on a real VPS; running the update server
```

## Development

Requires Go 1.26+ (the toolchain pinned in go.mod is fetched automatically) and Node 22+.

```sh
make web          # build the UI into web/dist (embedded into the binary)
make check        # gofmt, vet, staticcheck, tests (-race), govulncheck
make build        # bin/skpanel
```

To run locally without root, use three terminals:

```sh
make dev-agent            # agent on /tmp/skpanel-dev/agent.sock, admits your own uid
make dev-serve            # API on https://127.0.0.1:8443
cd web && npm run dev     # optional: Vite dev server with hot reload, proxies /api
```

## Installing a test build

Use an Ubuntu 22.04 or 24.04 test VPS:

```sh
make dist VERSION=0.1.0-dev
scp dist/skpanel_0.1.0-dev_linux_amd64.tar.gz root@test-vps:
ssh root@test-vps 'tar xzf skpanel_*.tar.gz && cd skpanel_*/ && ./install.sh'
```

The installer:

- creates the `skpanel` system user
- sets up `/opt/skpanel/releases/<version>` with an atomic `current` symlink
- installs `/etc/skpanel`, `/var/lib/skpanel` and `/var/log/skpanel`
- enables both systemd units and opens 8443/tcp in UFW if UFW is active
- waits for `/healthz`, then prints the URL and the certificate fingerprint

Updates will come from the signed TUF repository rather than apt. The updater owns `/opt/skpanel`, so the panel is shipped as a tarball, not a `.deb`.
