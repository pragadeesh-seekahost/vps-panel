# SeekaDock compared with cPanel

What a cPanel user expects, and where SeekaDock stands.

- **Have:** in SeekaDock today.
- **Planned:** chosen by the owner, on the checklist (`docs/dec-1-checklist.md`).
- **Later:** in the plan, after the chosen features.
- **Not decided:** not planned yet; the owner decides.
- **Not in v1:** left out of version 1 on purpose.

## Websites and domains

| cPanel | SeekaDock |
|---|---|
| Domains, addon domains, subdomains | **Have**: a site per domain, plus extra domains |
| www / non-www redirect | **Have** |
| Custom redirects (old page → new page) | **Planned** |
| Custom error pages (404, 500) | Not decided |
| Password-protected folders | **Planned** |
| Hotlink protection | Not decided |
| MultiPHP manager and INI editor | **Have**: PHP 8.1–8.4 per site, with the main PHP settings |
| SSL / AutoSSL | **Have**: Let's Encrypt with automatic renewal, or your own certificate |

## Apps

| cPanel | SeekaDock |
|---|---|
| WordPress Toolkit / Softaculous | **Have**: WordPress (install, updates, integrity check, one-click sign-in) |
| More one-click apps | **Later**: Laravel, Joomla, Drupal, Ghost |
| Node.js / Python apps | **Have** |
| Staging copy of a site | **Planned** |
| Git deployment from a repository | Not decided (today: git from the site's SSH shell) |
| Redis cache | Not decided (the panel can start and stop it if installed by hand) |

## Files and databases

| cPanel | SeekaDock |
|---|---|
| File manager | **Have** |
| FTP accounts | **Have** SFTP instead (safer); plain FTP not decided |
| MySQL / MariaDB | **Have**: MariaDB |
| PostgreSQL | **Planned** |
| phpMyAdmin | **Have** |
| Remote database access | Not decided |
| Cron jobs | **Have** |
| Terminal and SSH access | **Have** |

## Security

| cPanel | SeekaDock |
|---|---|
| Two-step login | **Have**: required for owners and admins |
| IP blocker | **Have**: firewall rules and Fail2ban bans |
| ModSecurity (web application firewall) | Not decided |
| ImunifyAV / malware scanner | **Have**: ClamAV plus our own signatures, nightly and on demand |
| Malware scan at upload time | **Planned** |
| SSH hardening, security updates | **Have** |

## Backups, stats and logs

| cPanel | SeekaDock |
|---|---|
| Backup wizard / JetBackup | **Have**: encrypted, scheduled, to this server, S3 or SFTP |
| Restore into a different site | **Later** |
| Visitor stats (AWStats), bandwidth per site | **Have**: visitor stats from the site's own log |
| Disk usage per site | **Have**: files, databases, backups, largest folders and files, a year of history |
| Error and access logs | **Have**: logs viewer |
| Resource usage | **Have**: monitoring and alerts |

## Accounts and the wider system

| cPanel / WHM | SeekaDock |
|---|---|
| Team members with limited access | **Have**: admins, site managers, viewers |
| API tokens | Not decided |
| Email accounts, webmail, spam filter | Not in v1 |
| DNS zone editor | Not in v1 |
| Many accounts on one server, reseller packages (WHM) | Not in v1 |
| Several servers from one panel | Not in v1 |
| AlmaLinux / Rocky (cPanel's systems) | **Later**, after Debian 12 |

## Where SeekaDock goes further

- Free and pre-installed. cPanel is paid per account.
- Every change to the server's configuration is tested first and undone if it fails.
- Turning the firewall on undoes itself unless you confirm, so you can't lock yourself out.
- Signed automatic updates that roll back by themselves.
- Recovers by itself after a crash, a full disk or low memory.
