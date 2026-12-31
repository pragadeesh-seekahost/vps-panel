# SeekaDock (skpanel): VPS control panel

A free, self-hosted control panel that ships pre-installed on every SeekaHost VPS. The customer opens `https://<server-ip>:8443`, claims the server, and manages it from the browser:

- monitoring and alerts
- websites, one-click WordPress, Node.js and Python apps, staging copies
- files, MariaDB and PostgreSQL databases, cron, SSH/SFTP, a browser terminal
- free SSL certificates
- firewall, Fail2ban, SSH hardening and malware scans
- scheduled backups with one-click restore

The panel runs entirely on the customer's server. It needs no SeekaHost, Virtualizor or WHMCS connection; the only central service is a static update server for signed releases.

- **Plan and roadmap:** [docs/PLAN.md](docs/PLAN.md)
- **How it fits together:** [docs/architecture.md](docs/architecture.md)
- **Security model:** [docs/threat-model.md](docs/threat-model.md)
- **Memory and disk it uses:** [docs/resources.md](docs/resources.md)
- **What changed:** [CHANGELOG.md](CHANGELOG.md)

## Status

**1.0.0-beta.1.** Every feature below is built, and the code has been reviewed and cleaned up for release (one database schema, shared helpers, short functions; see [CHANGELOG.md](CHANGELOG.md)). At rest the panel and its agent use about 50 MB of memory. Next: install on the test VPS and an external pentest.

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
  - Staging copy of a site, pushed back to live when ready; redirects per site.
  - PostgreSQL databases next to MariaDB; phpMyAdmin behind the panel's sign-in.
  - Node.js and Python apps, each run as its site's user behind Nginx.
  - Browser terminal as the site user (and a root terminal for owners and admins).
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
- **Interface:** light sage-green design that works on desktop and phone; pages load on demand (87 KB on the first visit).

Every push installs the panel on real Ubuntu 22.04, 24.04 and 26.04 VMs in CI and runs claim, sign-in, service control, web stack install, site isolation, certificates (against a local ACME server), databases, cron, file manager, SFTP chroot, site-scoped users, WordPress, firewall with automatic undo, Fail2ban, SSH port change, malware detection and quarantine, backup and restore, update, rollback and forced-upgrade checks (`test/integration/run.sh`).

## Layout

```
cmd/skpanel/          the single binary: serve | agent | update | doctor | firstboot | image-prep | uninstall | claim-token | admin | db | version
cmd/skpanel-release/  update repository tool (never shipped to servers)
internal/             one package per area; see docs/architecture.md (Code layout)
web/                  React + TypeScript + Vite UI, embedded via go:embed
packaging/            install.sh, systemd units, SSH login message
image/                Packer template for the Virtualizor OS image
test/integration/     real-server tests (CI runs them on Ubuntu 22.04, 24.04 and 26.04)
test/vm/              reboot, full-disk and out-of-memory tests in a real VM
scripts/              install a build on a disposable test VPS
docs/runbooks/        testing on a real VPS; running the update server
```

## Development

Requires Go 1.26+ (the toolchain pinned in go.mod is fetched automatically) and Node 22+.

```sh
make web          # build the UI into web/dist (embedded into the binary)
make check        # gofmt, vet, staticcheck, tests (-race), govulncheck
make lint-web     # ESLint and Prettier for the UI
make build        # bin/skpanel
```

To run locally without root, use three terminals:

```sh
make dev-agent            # agent on /tmp/skpanel-dev/agent.sock, admits your own uid
make dev-serve            # API on https://127.0.0.1:8443
cd web && npm run dev     # optional: Vite dev server with hot reload, proxies /api
```

## Installing

There are three ways, and each installs the same release tarball on Ubuntu 22.04, 24.04 or 26.04:

- **A SeekaHost VPS** comes with the panel already installed, from the image in `image/`.
- **The one-line install command** on any other Ubuntu server (64-bit Intel/AMD or ARM):

  ```sh
  curl -fsSL https://updates.seekahost.com/skpanel/install.sh | sudo bash
  ```

  `skpanel-release publish` writes this script for every stable release. It downloads that
  release from the update server and checks it against the SHA-256 in the script before
  anything in it runs. The panel then takes its updates from the same server.
- **By hand:** download the release tarball, unpack it and run `./install.sh` in it (below).

### Installing a test build

Use an Ubuntu 22.04, 24.04 or 26.04 test VPS:

```sh
make dist VERSION=1.0.0-beta.1
scp dist/skpanel_1.0.0-beta.1_linux_amd64.tar.gz root@test-vps:
ssh root@test-vps 'tar xzf skpanel_*.tar.gz && cd skpanel_*/ && ./install.sh'
```

The installer:

- creates the `skpanel` system user
- sets up `/opt/skpanel/releases/<version>` with an atomic `current` symlink
- installs `/etc/skpanel`, `/var/lib/skpanel` and `/var/log/skpanel`
- enables both systemd units and opens 8443/tcp in UFW if UFW is active
- waits for `/healthz`, then prints the URL and the certificate fingerprint

Updates will come from the signed TUF repository rather than apt. The updater owns `/opt/skpanel`, so the panel is shipped as a tarball, not a `.deb`.

### Removing the panel

Over SSH, as root:

```sh
skpanel uninstall --yes
```

Without `--yes` it only says what goes and what stays. It removes the panel's services, files,
settings, logs and system user, phpMyAdmin, its port in UFW and its Fail2ban jail. Websites keep
running: their files, databases, Nginx, PHP, MariaDB, apps, certificates, email relay, SSH and
firewall settings and backups stay. Nothing renews the certificates, takes backups or scans for
malware after that. Copy each backup storage's password from the Backups page first, as the
backups cannot be opened without it.
