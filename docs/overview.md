# SeekaDock: overview

SeekaDock is a free, self-hosted control panel that comes pre-installed on
every SeekaHost VPS. The customer opens `https://<server-ip>:8443`, claims the
server and manages it from the browser. Nothing runs outside their server:
there are no calls home to SeekaHost, Virtualizor or WHMCS. The only central
service is a static server that hosts signed updates.

- **Runs on:** Ubuntu 22.04 and 24.04 (Debian 12, AlmaLinux and Rocky 9 next).
- **Ships as:** one Go binary (`skpanel`) with the React UI embedded in it.
- **Current version:** 0.9.x.

## What it can do

| Area | Features |
|---|---|
| **Websites** | Nginx, PHP 8.1–8.4 side by side and MariaDB, installed in one click. Each site has its own system user, PHP-FPM pool and folder, and sites are isolated from each other. Extra domains, www redirects, PHP version and settings per site |
| **HTTPS** | Free Let's Encrypt certificates with automatic renewal, or upload your own |
| **WordPress** | One-click install with hardened defaults; updates, file integrity check, one-click wp-admin sign-in, maintenance mode |
| **Apps** | Node.js and Python apps, run as systemd services behind Nginx |
| **Per-site tools** | File manager with a code editor, databases (import and export), cron jobs, SSH/SFTP locked to the site, a terminal in the browser |
| **Security** | Security score with one-click fixes, firewall (UFW) with automatic undo, Fail2ban, SSH hardening, automatic security updates, malware scans (ClamAV plus the panel's own web-malware signatures) |
| **Backups** | Encrypted restic backups to the server itself, S3 or SFTP; daily or weekly plans; restore all of a site, only its files, only its databases, or chosen files (a safety backup is taken first) |
| **Monitoring** | CPU, memory, disk, network and load, kept for 2 years; logs viewer; alerts by email, webhook, Slack, Discord or Telegram |
| **Users** | Owner, admins, site managers and viewers, each limited to chosen sites; activity log with tamper detection |
| **Updates** | Signed automatic updates (TUF), with a health check after each update and automatic rollback if it fails |
| **Resilience** | After a crash, unfinished jobs are repaired on restart; core services restart by themselves; the panel keeps working when the disk is full or memory runs low |

## How it works

```
Browser ──HTTPS──▶ skpanel serve  (unprivileged user "skpanel")
                     │  HTTP API, sessions, SQLite, embedded React UI
                     │
                     └─Unix socket─▶ skpanel agent  (root)
                                       a fixed list of typed, validated operations
```

- **Two processes, split by privilege.** The web-facing panel never runs as
  root. Anything that needs root goes to the agent over a Unix socket.
- **The agent only accepts calls from the panel.** It checks the caller with
  `SO_PEERCRED`, and offers only a fixed list of named operations, each
  validated. It never runs arbitrary commands.
- **Safe changes.** Every change to the server's configuration is tested
  (`nginx -t`, `php-fpm -t`) and rolled back if it is rejected.
- **Background jobs.** Long tasks run as jobs with saved steps and live
  progress.
- **Sign-in security.** Two-step login (TOTP) is mandatory. Sessions use
  `__Host-` cookies, with CSRF and Origin checks, rate limits and account
  lockout. Secrets are encrypted at rest.

## Tech stack

- **Backend:** Go 1.26, chi router, SQLite, restic for backups, TUF for
  signed updates.
- **Frontend:** React 18, TypeScript, Vite, Tailwind, TanStack Query,
  CodeMirror (code editor), xterm.js (terminal).

## Testing

On every push, CI:

- installs the panel on real Ubuntu 22.04 and 24.04 machines and runs the
  full flow end to end: sites, HTTPS, WordPress, firewall, backups and
  restores, updates and rollback, and crash recovery;
- boots full QEMU/KVM virtual machines and checks that everything comes back
  after a reboot, a full disk, and running out of memory.

## Where to look

- [`README.md`](../README.md): build, run locally, repository layout
- [`docs/architecture.md`](architecture.md): how the parts fit together
- [`docs/threat-model.md`](threat-model.md): the security model
- [`docs/PLAN.md`](PLAN.md): plan and roadmap

```sh
make web && make build   # bin/skpanel with the UI embedded
make check               # lint, tests (-race), vulnerability scan
make dist VERSION=x.y.z  # release tarballs
```
