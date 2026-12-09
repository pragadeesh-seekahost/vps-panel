# What the panel itself uses

Numbers for SeekaDock 1.0.0-beta.1. **Measured** means measured on the
development server (Ubuntu 24.04, 4 cores, 16 GB) on 7 December 2026.
**Estimate** means not measured yet; these are checked on the test VPS
after its reinstall (release step).

## Memory

On the test VPS (2 cores, 3.7 GB, Ubuntu 24.04), right after setting it up
and signing in: panel 40 MB, agent 29 MB. The whole server used 427 MB.

| What | Memory | How long | |
|---|---|---|---|
| Panel at rest | 26 MB | always | measured |
| Agent at rest | 24 MB | always | measured |
| One helper process (File Manager action, CLI command) | 20 MB | about 15 ms to start | measured |
| A login (password check) | +64 MB | 0.2 s; at most 2 at once | measured |
| 10 logins one after another | 123 MB in total at the peak, back to 50 MB right after | 2.4 s | measured |
| Backup of a 360 MB site with 5,000 files (restic, first run) | 129 MB | 2 s | measured |
| Backup again (nothing changed) | 56 MB | 0.6 s | measured |
| Restore of the same site | 61 MB | 1.7 s | measured |
| Malware scan of that site with the panel's own signatures | 23 MB | 9 s | measured |
| Malware scan with the official ClamAV signatures | 1 to 1.5 GB | while it runs | estimate; refused on servers under 2 GB RAM |
| WordPress install (WP-CLI and PHP) | 50 to 150 MB | under a minute | estimate |
| Disk usage measure (every 6 hours) | 10 to 50 MB per large site | seconds | estimate |
| Visitor stats (every 5 minutes) | under 20 MB | seconds | estimate |
| Visitor stats for a busy month (1 million log lines, 100,000 visitors) | 27 MB | 7 s | measured |
| File Manager: open a folder of 100,000 files (first 20,000 shown) | 10 MB | 0.1 s | measured |
| File Manager: delete that folder | 9 MB | 1 s | measured |

Backups, restores and scans run at low CPU and disk priority, so websites
stay fast while they run. restic uses more memory on servers with more
cores; on a 1 to 2 core VPS the backup numbers are lower.

Before this release, the panel and agent used 186 MB at rest, and 10 logins
left the panel holding 222 MB (still 96 MB after 3 minutes).

## Disk

| What | Size | |
|---|---|---|
| Program, per release | 24 MB (9 MB download) | measured |
| Releases kept | current and previous: 48 MB | measured |
| Monitoring history after 1 week | 19 MB | measured with a full week of points |
| Monitoring history after 90 days | 44 MB | measured with 90 days of points |
| Monitoring history after 2 years (it stops growing) | 54 MB | measured with 2 years of points |
| Panel database (users, sites, jobs, activity) | under 5 MB | estimate; history older than 1 year is removed |
| Web app, first visit | 87 KB (compressed) | measured |

Monitoring numbers are for 27 graphs (one disk, one network card). Each
extra disk or network card adds about 4 graphs, about 15% more.

Downloaded only when a feature is first used:

| What | Size |
|---|---|
| restic (backups) | about 25 MB |
| WP-CLI (WordPress) | 7 MB |
| phpMyAdmin | about 15 MB |
| DB-IP country list (visitor stats) | about 8 MB |
| Official ClamAV signatures (only if turned on) | about 300 MB |
