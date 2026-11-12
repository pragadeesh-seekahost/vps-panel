# Production plan: from "features work" to "a solid control panel"

skpanel controls a customer's whole server. Every feature must stay correct
after reboots, crashes, panel updates, manual changes and failures, and the
code must be built so other operating systems can be added without
rewriting features. This plan fixes the structure first, then audits and
tests every feature on Ubuntu 22.04 and 24.04, then adds other systems.

## What the audit found (November 2026)

| # | Finding | Why it matters |
|---|---|---|
| A1 | Ubuntu knowledge (apt, the ondrej PPA, `/etc/php/X/fpm`, `www-data`, `ssh.service`, ufw, unattended-upgrades) is spread over ~20 files; the OS is detected in three places (agent, doctor, sysinfo). | Adding Debian, AlmaLinux or Rocky would mean editing every feature. |
| A2 | Nothing re-applies the panel's settings to existing sites. A new release's improved templates reach a site only when someone edits it. | Fixes do not reach customers' servers. Example: 0.9.16's app memory fix applies to existing apps only after "Save". |
| A3 | No detection of configuration changed outside the panel. | A hand-edited vhost or pool silently differs from what the panel shows. |
| A4 | Each site's PHP error log (`~/logs/php-error.log`) is never rotated; panel logs rely on distribution defaults. | A noisy site fills the disk. |
| A5 | No free-space check before heavy jobs (backups, restores, WordPress, npm/pip, uploads). | Jobs fail half-way on a full disk instead of refusing with a clear message. |
| A6 | A few results are ignored where they matter: backup run status writes, WordPress plugin/theme lists, an app `start`. | The panel can show "running" forever or an empty list instead of an error. |
| A7 | Reboots are only simulated in CI; crashes (kill -9) during jobs and two changes at once are not tested. | These are exactly the moments customers lose trust. |

## Phase 1: one platform layer (structure for every OS) — done, see platform.md

A new package `internal/platform` becomes the only place that knows the
operating system. Features ask it; they never name a package, path,
service or command of a distribution.

- `platform.Detect()` reads `/etc/os-release` once and returns a `Profile`,
  or "unsupported" with a clear message. The agent, doctor, sysinfo,
  support bundle and installer all use it.
- A `Profile` answers:
  - **Packages:** install, remove, query and upgrade, with one lock. It also knows the package names: Nginx, MariaDB, PHP versions and extensions, Fail2ban, ClamAV, Python venv.
  - **PHP:** where each version comes from (native or an extra repository), and its FPM unit, pool directory, ini directory and socket.
  - **Services:** unit names for the web server, database, SSH and cron.
  - **Users:** the web server's user and group, plus the commands that create and remove users.
  - **Firewall:** the backend (ufw now, firewalld later), behind one interface.
  - **Automatic security updates:** turn on, turn off, check status.
  - **Paths:** Nginx include directories, logrotate, profile.d and the SSH configuration.
- Supported systems are a table. Today: Ubuntu 22.04 and 24.04. The
  installer, the agent and `skpanel doctor` refuse anything else with the
  same message.
- Contract tests run every feature's rendering against every profile, so a
  new OS proves itself before it ships.

## Phase 2: desired state and repair — done

- Every site, app, cron table, SSH setting, phpMyAdmin and the base Nginx
  configuration is rendered from the database (it already is). A
  **configuration version** is stored with what was last applied.
- After each panel update, a **Repair everything** job re-applies all of
  it automatically and reports per site. The same job is available as
  **Repair** per site and **Repair all** for admins.
- **Drift check:** doctor and Overview compare files on disk with what the
  panel would write, and show "changed outside the panel" with a Repair
  button. A Repair replaces the file, and the page says so first.

## Phase 3: maintenance and safety rails — done

- One logrotate configuration owned by the panel, for every log it
  creates (site PHP errors, Nginx site logs, panel logs). It doesn't depend
  on the distribution's defaults.
- Free-space checks before backups, restores, WordPress installs, package
  installs and uploads, with "needs about X GB, Y GB free".
- Every remaining ignored error is reviewed. Each one is either reported to
  the user or written down as deliberate cleanup.

## Phase 4: feature-by-feature audit — done (0.9.20)

What it found and fixed, each with a test:

| Area | Finding | Fix |
|---|---|---|
| Sites | Two requests at once could claim the same host name; a site whose job could not start stayed "creating"; a refused change kept unapplied settings | One lock around check-save-start; failed starts are rolled back |
| SSL | New aliases were not on the Let's Encrypt certificate; sites in error were not renewed | The certificate is extended in the same job; renewal includes them |
| Backups | A scheduled run that could not start was only logged | Recorded as a failed run, alert sent once a day |
| Updates | An automatic update restarted the panel in the middle of a backup or restore | Updates wait for running jobs; "Update now" names them |
| Firewall | A rule added while a change waited for confirmation vanished with the undo | Changes wait; turning off replaces the undo |
| SSH settings | A port change during a pending firewall change could lock SSH out; the saved choice could fall behind sshd | Refused while pending; saved in one transaction with the drop-in |
| Fail2ban | Concurrent configuration writes could interleave | Serialized; settings saved with the jails; "Add my address" |
| Databases | WordPress's database and user could be deleted (site down); a crashed import left a privileged temporary user | Protected; leftovers removed at agent start |
| Files | Unpacking could fill the disk | Stops at 1 GB free |
| Terminal | An open terminal outlived sign-out, revocation and role changes | Re-checked every 30 seconds |

Reviewed with no change needed: cron (crontab written inside the
database transaction), WordPress sign-in links (one-time, 2 minutes),
phpMyAdmin logins (expire and are swept), sessions (revoked on password,
role and 2FA changes), alerts, SSH/SFTP keys.

For each feature, the code is read end to end. The review checks each user
journey (first time, normal use, wrong input, undo), failures half-way,
reboots, two people at once, hand edits, and the user's role (owner,
admin, site manager, viewer). Every finding gets a fix and a test.

Features, in order of risk:
1. **Sites:** PHP, static, Node.js, Python, plus domains and www.
2. **SSL:** Let's Encrypt, renewals, and your own certificate.
3. **Backups and restore:** local, S3 and SFTP.
4. **Updates and rollback.**
5. **Firewall.**
6. **Fail2ban.**
7. **SSH settings.**
8. **Databases and phpMyAdmin.**
9. **Files.**
10. **WordPress.**
11. **Cron.**
12. **SSH/SFTP access.**
13. **Terminal.**
14. **Users, roles, 2FA and sessions.**
15. **Monitoring, alerts and logs.**
16. **Malware and the security score.**
17. **Doctor, support bundle and help.**

## Phase 5: real-machine resilience tests (CI) — done (0.9.21)

CI now boots Ubuntu 22.04 and 24.04 virtual machines (QEMU/KVM, 2 CPUs,
4 GB) set up like a customer's server, and kills the panel and agent
mid-job on real servers. Found and fixed:

| Situation | Was | Now |
|---|---|---|
| Panel killed while changing a site | Config files could be half old, half new until someone pressed Repair | Repaired by itself after the restart (an interrupted delete waits to be deleted again) |
| Backup killed | Its lock stayed; every prune and check failed afterwards | Stale locks cleared; dumps of cut-off backups removed |
| Malware scan cut off | "Running" for ever | Marked failed |
| Reboot with a full disk | The panel did not start | The panel starts |
| Panel or agent crash loop | systemd gave up after 5 tries | Retries for ever |
| Out of memory | The panel could be killed first | Site processes go first |
| MariaDB, Nginx, PHP-FPM, Fail2ban fail (full disk at boot) | Stayed down after the cause was gone | Started again every 30 seconds |

Passing on both systems: a real reboot; a 100% full disk and a reboot
with it full; a process eating all memory; kill -9 of the panel during a
site creation; kill -9 of the agent during a backup; two changes to one
site at once; updates waiting for a running backup.


Planned:
- A real virtual machine inside CI (KVM) for tests a runner can't do:
  - **Real reboot:** sites, apps, cron, firewall, Fail2ban and SSL all come back.
  - **Full disk.**
  - **Low memory.**
- Crash tests: the panel and agent are killed with `kill -9` during each
  kind of job. The panel must recover with no half-done state.
- Parallel tests: two changes to the same site, a backup during a site
  edit, an update during a backup.
- Upgrade tests from every release customers may have, not just the last
  one.

## Phase 6: security review of the whole panel again

Privilege boundaries, inputs and secrets, now including terminals and apps.

## Phase 7: release and your VPS

Release, then the remaining Node.js tests on your VPS with a real domain.

## Later: more operating systems

With Phase 1 in place, each new system is a new profile plus a CI job:
Debian 12 first (closest to Ubuntu), then AlmaLinux and Rocky 9 (dnf,
firewalld, SELinux, the `nginx` user, Remi PHP).
