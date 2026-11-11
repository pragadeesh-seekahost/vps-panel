# Operating systems: the platform layer

`internal/platform` is the only part of skpanel that knows about Linux
distributions. Everything else asks a **Profile**.

## What a profile answers

| Area | Examples (Ubuntu) |
|---|---|
| Identity | `ubuntu-24.04`, "Ubuntu 24.04 LTS", matched from `/etc/os-release` |
| Packages | Nginx, MariaDB, PHP per version, Python for apps, firewall, Fail2ban, ClamAV, automatic updates, OpenSSH |
| Package manager | query, refresh, install (keeping changed config files), upgrade all, pending and security updates, extra repositories, automatic updates on/off, "restart required" |
| PHP | native version, extra repository (`ppa:ondrej/php`), FPM unit, binary, CLI, pool directory, socket directory, shared library directory |
| Web server | its user and group (`www-data`), binary, the stock default site to replace |
| Database | where the panel's tuning file goes, the client |
| SSH | daemon, drop-in directory, runtime directory, `nologin` shell |
| Services | unit names: web server, database, SSH, cron, Fail2ban, Redis, ClamAV |
| Firewall | the tool the panel drives (`ufw`) |

## Rules

- No distribution name may appear in a Go string outside `internal/platform`.
  `TestNoDistributionKnowledgeOutsidePlatform` fails the build otherwise.
- Every profile must answer every question:
  - `TestProfileContract` checks the profile itself.
  - `TestRenderEveryProfile` renders every kind of site with every profile.
- Supported systems are listed once, in `platform.go`. The installer
  (`skpanel platform`), the agent and `skpanel doctor` all use that list.

## On a system without a profile

- The installer refuses to install unless it gets `--force`.
- The agent still starts, so the owner can sign in, read logs, use files and
  the root terminal, and update the panel. Every other operation answers
  "skpanel supports … ; this server runs …" instead of guessing.
- The Overview shows "The panel does not support this system".
- `skpanel doctor` reports the problem as a failure.

## Adding a distribution

1. **Debian family** (for example Debian 12): add a constructor next to
   `ubuntu()` in `debian.go`. PHP's extra versions come from
   `packages.sury.org` instead of a PPA, so the repository setup goes into
   `apt.AddRepo`.
2. **New family** (for example AlmaLinux or Rocky 9):
   1. Write a `PackageManager` (dnf).
   2. Add a profile. These systems differ:
      - Nginx runs as the `nginx` user.
      - PHP comes from Remi.
      - SSH runs as `sshd`.
      - Cron runs as `crond`.
      - The firewall is firewalld.
   3. Firewall changes are refused until the firewalld backend exists.
      Write that backend behind the same operations that ufw uses today.
   4. SELinux needs file contexts for site homes and sockets.
3. Add the release to the CI matrix (`integration` and `upgrade` jobs).
   The real-server tests decide whether it ships.
