# Threat model

Reviewed for 1.0.0-beta.1 (December 2026). Reviewed again before the external pentest. The last column is the release step that added the mitigation.

## Assets

- Root on the customer's VPS.
- Customer data: site files, databases, backups and their encryption passwords.
- Panel credentials, TOTP secrets and session tokens.
- The update signing keys. These protect every customer server at once, so they are the highest-value asset.

## Actors

- **Anonymous internet attacker** who can reach `:8443` and the hosted sites.
- **Malicious or compromised site code** (for example a hacked WordPress plugin) running as that site's Linux user.
- **A site user with limited panel access** (`site_manager`).
- **Network attacker** between the customer and the panel.
- **Attacker who controls the update CDN or DNS.**

## Trust boundaries and mitigations

| Boundary | Threat | Mitigation | Step |
|---|---|---|---|
| Internet → API | RCE or logic bug in the web layer | API runs unprivileged in a systemd sandbox (ProtectSystem=strict, no capabilities, seccomp `@system-service`); root work only via the agent's typed allow-list | 0 ✅ |
| API → agent | Abuse of root agent by other local users | Socket 0660 root:skpanel + SO_PEERCRED uid check; unknown ops/fields rejected; no shell | 0 ✅ |
| API → agent | Argument injection via unit/domain/path values | Per-op `Validate()` allow-lists; `exec` argv with `--` | 0 ✅ (services) |
| Browser ↔ API | XSS, clickjacking, MIME sniffing | Strict CSP, frame-ancestors none, nosniff; React escaping | 0 ✅ |
| Browser ↔ API | MITM on first visit (self-signed cert) | Fingerprint printed in installer output and MOTD; LE cert once a hostname is set | 1 ✅ (fingerprint) / 3 ✅ (LE) |
| Unclaimed panel | Someone claims the server before the owner | ~79-bit claim code (16 characters, 7-day expiry, rate limited, stored hashed), shown only to root (MOTD, `skpanel claim-token`); claim endpoints refuse once claimed | 1 ✅ |
| Login | Credential stuffing, brute force | argon2id, mandatory owner TOTP with replay protection, per-IP limits + account lockout, Fail2ban jail for the panel's auth log | 1 ✅ |
| Session | CSRF, session theft | `__Host-` SameSite=Strict HttpOnly cookies, CSRF header + Origin check + JSON-only bodies, idle/absolute timeouts, password re-entry for sensitive actions | 1 ✅ |
| Site ↔ site | Cross-site file read/write | Per-site Linux user + PHP-FPM pool, 0750 homes, open_basedir | 3 ✅ |
| File manager | Path traversal, symlink escape, zip-slip | fs-worker drops to the site uid; `openat2(RESOLVE_BENEATH)`; extraction limits; fuzzing | 4 ✅ |
| Update channel | Malicious, tampered or rolled-back update; freeze attack | TUF with a pinned root: signatures, expiring metadata (timestamp 3 days), version monotonicity, length + SHA-256 per artifact, signed per-arch metadata; the binary must report the signed version; health gate + DB-restoring rollback; withdrawn versions force-upgraded. CI covers tampered artifacts, tampered metadata, a foreign root and expired timestamps | 1 ✅ |
| Update channel | Compromise of an online signing key | Root key offline; online keys limited to their role; rotation via a new signed root (`skpanel-release root`), which installed panels follow | R1 ✅ |
| Unclaimed panel | Brute-forcing root's password through the claim page | Per-client limits (5/min, IPv6 by /64) plus agent-side spacing (≥1 s per check); the same password is already exposed to SSH; can be disabled; refused once claimed | 1 ✅ |
| OS image | Secrets or identity shared between servers from one template | `image-prep` wipes panel state, keys, TLS, logs, SSH host keys and machine id (refuses on a claimed server); every server generates its own on first boot | 1 ✅ |
| phpMyAdmin | Reaching other sites' databases, or phpMyAdmin bypassing the panel's sign-in | Official release pinned by SHA-256; runs as its own user in its own PHP-FPM pool (open_basedir, no shell functions) whose socket only the panel's user can open, so it is reachable only through `/pma/` behind the panel session; logins are temporary MariaDB users (≤8 h, swept when expired, dropped on sign-out and site deletion) granted only `<slug>\_%`; passwords never reach the browser; the panel's session cookie and `X-Skpanel-*` headers are stripped before PHP; only three PHP entry points and plain static files are served | M3 ✅ |
| phpMyAdmin | An XSS bug in phpMyAdmin acting on the panel (same origin) | phpMyAdmin's own CSP and token checks; only owners, admins and site managers can open it; the most damaging panel actions need the password re-entered (below), which a script cannot supply; remaining risk accepted, as with cPanel and Plesk which also serve it same-origin | M3 (accepted) |
| Session | A stolen or left-open session used for destructive actions | Deleting sites or databases, restores, WordPress removal, user and role changes, firewall and SSH server changes, security fixes, revealing backup passwords and applying updates need the password entered within the last 10 minutes (signing in counts); wrong guesses count as failed sign-ins (rate limit, lockout, Fail2ban) | 8 ✅ |
| Browser terminal | A stolen session or cross-site page opening a shell | WebSocket accepted only from the panel's own origin, behind the session cookie; website terminals run as the website's user (same isolation as SSH shell) and need change rights on that site; the root terminal is owners/admins only and needs the password re-entered within 10 minutes; at most 20 terminals, closed after 30 min idle or 12 h; opening and closing are in the activity log; the shell's process group is killed when the browser goes away | T1 ✅ |
| Node.js and Python apps | A customer app that is compromised or misbehaves, reaching other sites, the panel or root | Each app runs under systemd as its website's own user (`NoNewPrivileges`, `ProtectSystem=full`, `PrivateTmp`, memory and task limits), listens only on 127.0.0.1 behind Nginx; an nftables guard on locally sent packets lets only the website's own user answer on its port and only that user, the web server and root connect to it, so another website's code (app, PHP, cron, shell) can neither reach the app past Nginx nor take over its port while it is stopped (loaded at boot before any app starts, and again by the agent at start); the start script and unit are root-owned and written from validated settings (one-line command, no `sh -c` in the agent); environment variables are stored sealed with the server's secret key, their values shown only to people who may change the site and never written to the activity log; the env file is root-only (0600) and read by systemd; Node.js downloads are pinned to a version and SHA-256; npm and pip run as the site user, never as root | N1 ✅ |
| Dependencies | Known vulnerabilities in Go modules or UI packages | govulncheck in CI; npm audit clean (runtime and build tools) | 8 ✅ |
| Backups | Disclosure of off-site backups | restic client-side encryption; password stored encrypted with `secret.key` | 7 ✅ |
| Visitor stats | Visitors writing hostile text into the access log (paths, referrers, browser names) that the agent parses as root and the UI shows; tracking visitors | The log is opened with `O_NOFOLLOW` (only the site's own `/var/log/nginx/skp-<slug>.access.log` and its `.1`) and parsed as JSON with size caps per read, entry and list; values are shown as text (React escaping). Visitors are kept as day-keyed HMAC hashes (key in the panel's settings) deleted after a day; addresses never leave the agent | 6.5 ✅ |
| Visitor stats | A tampered country database (it cannot be pinned: a new one each month) | Fetched over HTTPS from DB-IP, size-capped, opened with a memory-safe reader and accepted only if it is a country database; only a country code is read from it | 6.5 ✅ |
| Disk usage | A site user planting links, hard links, deep trees or millions of files so that measuring it reads other sites or the system, double counts, or never ends | The walk runs as the site user (the file worker), with `O_NOFOLLOW` on every step: links are not followed and nothing the user cannot read is opened. Hard links count once (by inode); the walk stops at 5 million entries and 128 levels and the job times out after 45 minutes; one measure at a time. Only sizes and paths inside the site go back to the panel, shown as text | 6.6 ✅ |
| Activity log | Covering up actions by editing the log | Hash chain over every row, verified in the UI; JSON-lines mirror for off-box shipping | 1 ✅ |
| Secrets at rest | Reading TOTP seeds from a copied database | XChaCha20-Poly1305 with a per-server key, bound to the row (AAD) | 1 ✅ |
| Logs viewer | Reading arbitrary files or running commands through log filters | Agent runs journalctl with argv only; unit allow-list, priority/time enums, regex-quoted search, cursor charset check, 500-entry/1 MB cap; owner/admin only | 2 ✅ |
| Alert channels | Leaking SMTP passwords / bot tokens; header injection in mail | Channel config sealed with secret.key, masked in API; recipients/sender validated, CR/LF rejected; Slack/Discord hosts pinned | 2 ✅ |
| Login | A burst of logins exhausting memory (each password check takes 64 MB) | At most 2 checks at once, the rest wait; per-IP limits; memory returned to the system right after each check | 1.0 ✅ |
| Upgrade | Taking over a database the new version does not understand | A database from a 0.9 test release is refused before anything changes (`skpanel db check`), and the old panel keeps running | 1.0 ✅ |

## Open items

- [ ] Decide the panel's own licence and check bundled components' licence obligations.
- [ ] Define who holds the TUF root keys and the signing ceremony.
- [ ] Decide whether owner 2FA can ever be optional, given the recovery-CLI path (today: always required; the CLI can only reset it, which forces re-enrolment).
- [ ] Any shell user on the server sees the claim code in the SSH login message until the server is claimed. Fine on a fresh VPS (root only); revisit if images ever ship extra users.
