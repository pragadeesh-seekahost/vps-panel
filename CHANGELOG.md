# Changelog

## 1.0.0-beta.1 (in progress)

### Added

- **Ubuntu updates that do not stop at questions:** Install updates checks
  first that the disk and /boot have room, finishes an install cut off
  earlier and keeps GRUB's boot disk right (also every 6 hours, for
  Ubuntu's own nightly updates), so GRUB's "which disk?" question never
  stops an update. Settings files the owner changed, such as sshd_config,
  are kept. Afterwards it checks every update finished and the web server,
  PHP, databases and apps run again. Packages now install in their own
  systemd unit, so an update finishes even if the agent restarts. If an
  update still stops at a question only a person can answer, the score
  shows **No update is stuck** and **Finish in terminal** carries the update
  on with the question shown; closing the page does not stop it.

- **Removing the panel:** `skpanel uninstall --yes`, run as root over SSH,
  removes the panel and leaves the websites running with their files,
  databases, web server, apps, certificates, email, SSH and firewall
  settings and backups. Without `--yes` it says what goes and what stays,
  and asks the owner to copy the backup passwords first.

- **One-line install command:** `curl -fsSL
  https://updates.seekahost.com/skpanel/install.sh | sudo bash` installs the
  panel on any Ubuntu 22.04, 24.04 or 26.04 server, Intel/AMD or ARM. The
  script is written with each stable release, downloads it from the update
  server and checks it against the release's SHA-256 before anything in it
  runs; the panel then updates from the same server.

- **Website email:** every website's emails (password resets, contact
  forms, orders) go out through an email service the owner already has,
  such as Gmail, Brevo, Amazon SES, Mailgun or SendGrid. The panel signs in
  to the service before turning it on, and says why when it cannot. PHP's
  mail() works with no change; apps send to localhost, port 25. The
  Website email page shows today's emails (sent, waiting, failed, with the
  reason), each website's share, a test email and a retry of waiting ones.

- **Deploy from Git:** a website's Deploy tab connects a branch of a Git
  repository over https, or over SSH with the website's own deploy key.
  A deploy puts the code in the website's code folder, leaves files the
  repository doesn't have (uploads, .env) alone, then installs the
  packages: npm and its build, or pip, and a restart for an app; Composer
  for a PHP site. Automatic deploys check the branch every 2 minutes. Every
  deploy is listed with its commit, who started it, how it ended and its
  log.

- **Ubuntu 26.04 LTS:** the panel installs and runs on Ubuntu 26.04, as on
  22.04 and 24.04, from the same download. Websites use the PHP 8.5 that
  comes with it; databases use its MariaDB 11.8 and PostgreSQL 18. The
  ondrej/php packages have no PHP 8.1 to 8.4 for Ubuntu 26.04 yet, so the
  panel offers them there once they are published, by itself. Until then,
  phpMyAdmin (which runs on PHP 8.4 or older) says why it cannot be set up
  there. Moving an existing server from 24.04 to 26.04 with an Ubuntu
  release upgrade is not tested: install the panel on a fresh 26.04 server.

- **Only PHP versions a server can install are offered.** The panel reads
  which versions the ondrej/php packages publish for the server's Ubuntu
  release (without adding them to the server) and lists the others with a
  note instead of an install button. Installing one that is not published
  is refused before anything changes.

- **Visitors across the server:** the Overview's Websites card and the
  Websites page show each website's visitors today, and the card adds them
  up for the whole server. A website's overview compares today's visitors
  with the same time a week earlier ("+15% vs last week").

- **Alert channels can be switched off** without deleting them: alerts go
  only to channels that are on, and Send test still works on one that is
  off.

- **When a ban ends:** Security > Fail2ban shows, for each banned address,
  when its ban ends (or that it lasts until someone lifts it), soonest
  first.

- **Root's SSH keys listed:** Security > SSH lists the keys in root's
  authorized_keys with their name, type and fingerprint, instead of only
  counting them. Lines that are not keys are no longer counted, as SSH
  ignores them too, so "keys only" is offered only when a real key is there.

- **Backup storage size:** each backup destination shows what its backups
  take up there (compressed, without duplicates), measured after every
  backup run and check.

- **PHP 8.5** for websites, on every Ubuntu the panel supports. phpMyAdmin
  keeps running on PHP 8.4 or older until its release supports 8.5.

- **Python version for apps:** a Python app can now choose Python 3.12, 3.13
  or 3.14 (3.13 for new apps), from the official standalone builds, pinned
  and checked against their published checksums, the same on every Ubuntu.
  Changing the version makes the app's virtual environment again and
  installs its packages. Apps made before keep the server's Python 3 until
  their owner chooses a version.

- **Node.js 26, and Node.js 20 retired:** new apps can use Node.js 22, 24
  (the new default) or 26. Node.js 20 gets no more security fixes, so it is
  no longer offered; apps already on it keep running and show a warning
  until they are moved. Node.js 22 and 24 are updated to 22.24.0 and
  24.24.0 with their security fixes.

- **Busy ports named:** when Nginx (or another service) cannot start
  because a program already uses its port, the error now names that
  program and its process numbers, or says the port is free again.

- **Notes on the App page and in help:** app variables reach only the app,
  not terminal commands or cron jobs (use a `.env` file for those), and
  Python apps should use PyMySQL for MySQL or MariaDB.

- **PHP with PostgreSQL and SQLite:** every PHP version now comes with the
  `pgsql` and `sqlite3` extensions, so PHP sites can use the PostgreSQL
  databases the panel creates, and Laravel's default SQLite works.
  Existing servers get them from the repair after the update.

- **Static files for apps:** an app's settings can list up to five web
  addresses (such as `/static/`) whose files Nginx sends itself from a
  folder in the app (such as Django's `staticfiles`). Hidden files are never
  sent, and links to other users' files are refused.

- **Composer:** installing PHP now also installs Composer (a pinned
  release, checked against its published checksum). `composer` works in
  website terminals, cron jobs and "Run now", with the website's own PHP.
  Existing servers get it from the repair after the update.

- **Web folder:** a PHP or static site can now serve a folder inside its
  files (Settings, "Web folder"), for Laravel, Symfony and other apps that
  keep their code and `.env` next to the part visitors see. Symlinks are now
  checked from the site's files folder on, so a web folder replaced by a
  link to another site's files is refused.

- **Each site's own PHP in the terminal and cron:** `php` in a website's
  terminal, its cron jobs and "Run now" is now the website's PHP version, not
  the server's default. Cron jobs and "Run now" of Node.js and Python apps
  also get the app's Node.js or virtual environment, as the terminal did.
  Existing sites and crontabs get this from the repair after the update.

- **Building Node.js apps:** "Install dependencies" now also runs
  `npm run build` when `package.json` has a build script, so Next.js, Nuxt
  and NestJS apps start without a manual build. The build sees the app's
  environment variables; a failed build is shown with its output and the
  app is not restarted.

### Fixed (found in the code review)

- **Starting on a completely full disk:** after a reboot with no room left
  at all, the panel could fail to start, because its database needs a few
  blocks to open. Its databases now keep their working files between runs,
  so opening them needs no new room. The panel also keeps 8 MB in reserve,
  releases it to start on a full disk, and keeps it again once there is
  room: other programs could take that room first, so the reserve alone
  was not enough.

- **Tools that save settings in the home folder:** a website's home folder
  belongs to root (SSH and SFTP lock the site user into it), so tools such as
  Laravel's `php artisan tinker` failed when they tried to create `~/.config`.
  Each site now has its own `~/.config`, `~/.cache` and `~/.local` folders.
  `~/.cache` is left out of backups. Existing sites get them from the repair
  after the update.

- **HTTPS for unknown names:** HTTPS for a domain that no site on the
  server serves (one pointed at the server before its site exists, or
  someone typing the server's IP) showed another site, the first one with a
  certificate. Such requests now get no page.
- **Panel says done too early:** after a change, the panel reported success
  as soon as Nginx had been told to reload, so for a moment the old settings
  could still answer (a new certificate not yet served). It now waits until
  Nginx runs with the new settings.
- **Going back by hand:** `skpanel update rollback` refused to run on a
  server installed with `install.sh` (no update keys). Going back to the
  release before needs no keys and now works there too.
- **Cron jobs:** a scheduled command that ended in a comment (`# note`) or
  `&` never ran: the line failed in bash and nothing was logged. Commands
  now run the same way as "Run now". Existing crontabs are rewritten by the
  repair that runs after the update.
- **SSH settings:** saving with the port field empty moved SSH back to port
  22 without opening 22 in the firewall, which could lock SSH out. An empty
  port now keeps the current one, as the page says.
- **File Manager:** copying a folder, or downloading it as a zip, left out
  everything past the first 20,000 entries of a large folder, without an
  error. Folders are now copied whole (up to the 50,000-file limit for one
  copy or zip; beyond it the copy stops with a clear message).
- **File Manager:** a full disk during a file action showed as an internal
  error (HTTP 500); it now shows as "the disk is full" (HTTP 507).
- **Staging:** a staging copy could be deleted while it was being pushed to
  live, which left the live databases half replaced. Deleting now waits
  until the push has finished.
- **Database reads:** three places (the migration safety check, the malware
  "fixed elsewhere" sweep, the backup schedule) treated a database read
  error as a clean result.

### Hardened

- Site system accounts with user or group id 0 are refused, so file
  workers, cron jobs and terminals can never run as root.
- A new site's welcome page is created without following a link that might
  already sit in its folder.

### Changed

- **Adding a backup destination that already holds backups:** the panel
  now says the place already holds backups from the panel and offers the
  two ways on: connect them with their repository password, or pick
  another folder for new ones. Before, it tried the new password on the old
  backups and reported "the repository password is wrong". Ticking that a
  destination already holds backups now only connects: where there are
  none, it says so instead of starting new ones. A new guide, **The
  repository password**, covers seeing the password again, starting fresh
  and starting over with a new one.

- **Faster first page:** the panel downloads 82 KB of script on the first
  visit instead of 190 KB (compressed). Each page and the help guides load
  when first opened.
- The web app is checked by ESLint (strict, type-aware) and Prettier on every
  CI run.
- **Database:** the 17 step-by-step database changes of the 0.9 test
  releases are now one schema. A server set up by a 0.9 test release is not
  upgraded: the installer stops before changing anything, says why, and the
  0.9 panel keeps running. Reinstall such a server.
- `skpanel db check FILE` tells whether a panel database can be upgraded,
  without changing it.
- **Monitoring** history takes about 40% less disk: each graph's name is
  stored once instead of with every point.
- **Logins** give their memory back at once: 10 logins in a row left the
  panel holding 222 MB (96 MB still after 3 minutes); now it is back to
  26 MB right after.
- The installer keeps the current and previous release, like the updater
  (it kept three).
- `docs/resources.md` lists the memory and disk the panel itself uses.

- The privileged agent no longer runs with systemd's RestrictSUIDSGID
  setting. It blocks the openat2 system call, which tar on Ubuntu 26.04
  uses, so unpacking Node.js, Python and phpMyAdmin failed there, and so
  did tar in a website's terminal or build step.
- **Guide search** floats at the bottom centre of every page, tinted mint to
  sky blue. It shrinks to a small button when you scroll down and comes back
  when you scroll up, point at it or click it; / still jumps to it.
- **Account menu:** clicking your name opens Account security, Help, the
  Terminal (owners and admins), the light or dark theme, and Sign out, so the
  main menu has room. Menu labels and icons are black in the light theme.
- **Setting up the web server** starts from what the server will host:
  WordPress and PHP sites (recommended), apps only, or everything. Other PHP
  versions and the databases are one click away under "Change versions and
  databases". The install shows its progress step by step, and one that
  fails leads back to the choices.

### Fixed

- A field the browser filled in (a saved email or password) turned the
  browser's own blue; it now keeps the panel's colours.
- A package server that was briefly busy (an answer of 503) failed the whole
  install. Package downloads are now retried a few times, waiting a little
  longer each time.

### Removed

- Unused code: site database wrappers, two unused sign-in errors, an unused
  file-operation check, unread fields, an unused page header component.
- A 27 MB build left in the repository by mistake.

### Known limits

- If one backup runs past midnight, a second plan scheduled late the same
  evening (for example both at 23:00) skips that day's run.
- Viewers can read a site's files and download its database exports
  (they cannot change anything). Give the viewer role only to people who may
  see the site's data, including passwords stored in its files.
- Closing a terminal ends what was started in it, also with `nohup`.
