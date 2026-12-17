# SeekaDock 1.0 testing report

Final, Monday 14 December; release status updated Wednesday 16 December;
every kind of app tested 16 and 17 December; Python and Node.js versions,
ARM, Firefox and Safari, a 1 GB VPS and every app on every version added
17 December.
Code released as 1.0.0-beta.2: commit `e19ad9e` on branch
`claude/nifty-albattani-9ndggj`.

## In short

From 9 to 14 December every part of the panel was tested from every angle
we could think of: each page and button, each permission, random and hostile
input, settings in every combination, failures in the middle of every job,
security, heavy loads and the upgrade from 1.0.0-beta.1.

**53 problems were found and fixed** (counting each separate fault). Each
fix comes with an automatic test that failed before the fix and passes after
it, so the problem cannot come back unnoticed. The most serious ones are
marked ★ below.

## Release status

| Item | Status |
|---|---|
| All local checks (code checks, all tests with the race checker, web app checks, script checks) | Pass |
| Full GitHub test run on real Ubuntu 22.04 and 24.04 servers | **Passed on 16 December** for `e19ad9e` (run 49750775964, all 11 jobs). |
| Full GitHub test run after every app type was tested | **Passed on 17 December** for `e295cb7` (run 49973634558, all 13 jobs, with the new framework job). Not built yet. |
| Full GitHub test run with the Python and Node.js versions | **Passed on 17 December** for `0b4bb4c` (run 50000419019, all 13 jobs). Not built yet. |
| Full GitHub test run with ARM, the upgrade from beta.2 and the port 443 fix | **Passed on 17 December** for `5f28395` (run 50020878901, all 19 jobs: 4 on arm64). Not built yet. |
| Full GitHub test run with Firefox and Safari, a 1 GB VPS and every app on every version | **Passed on 17 December** for `379f6e5` (run 50063384026, all 27 jobs). Not built yet. |
| 1.0.0-beta.2 build | **Built** from `e19ad9e` (amd64 and arm64, with `SHA256SUMS`). Install over beta.1 in place with `install.sh`. |

**16 December: four full runs on real servers.** The repository was made
public for the day so the runs cost nothing. Runs 1 to 3 found these, each
fixed with a test that failed first (the count above is the week's; these
come on top):

- ★ HTTPS for a domain no site serves (pointed at the server before its
  site exists, or the server's IP) showed another customer's site. It now
  gets no page.
- After a change, the panel said "done" about 60 ms before Nginx used the
  new settings (a new certificate not yet served). It now waits.
- `skpanel update rollback` refused to run on servers installed with
  `install.sh`. It now works there.
- A failed service start only said "see journalctl"; the panel now shows
  the service's own last log lines.
- Test fixes (no product change): the upgrade test checked PHP before the
  repair after the update had finished; two real-server tests rewrote the
  same test user's crontab at the same time.

One failure was not explained: in run 3, Nginx did not start during the
web stack install on Ubuntu 22.04. It did not happen in run 4, nor in any
other 22.04 job. If it happens again, the panel and the test now show
Nginx's own error.

## Every kind of app (16 and 17 December)

A new real-server test deploys real apps through the panel the way a
customer would, on Ubuntu 22.04 and 24.04, over HTTP and HTTPS. It
**passes on both** (run 49972323890, commit `2e9ed9e`).

| Kind | Apps | What is checked |
|---|---|---|
| Node.js | Express, Next.js, Nuxt, NestJS | install and build from the App page, Nginx sends the built files, app variables, Node.js 22 to 24 |
| Python | FastAPI, Django | pip, uvicorn and gunicorn, WebSockets, Django migrations and static files from "Run now", the admin page, MariaDB and PostgreSQL, backup and restore of the app with its database |
| PHP | Laravel | Composer, the "public" web folder, `.env` not served, MariaDB then PostgreSQL, a queued job, the scheduler from cron, PHP 8.3 to 8.4, a staging copy pointed at its own database |
| All | | deleting each site removes its app, files and databases |

What was missing, and was added to the panel (each with tests):

- **Build step:** "Install dependencies" now also runs `npm run build`.
- **Web folder:** a PHP site can serve a folder inside its files (Laravel's
  `public`).
- **Composer** comes with PHP.
- **Static folders for apps:** Nginx sends an app's built files itself.
- **Each site's own PHP, Node.js or Python** in its terminal, cron jobs and
  "Run now", not the server's default.
- **PHP for PostgreSQL and SQLite:** the `pgsql` and `sqlite3` extensions.

## Python and Node.js versions (17 December)

The owner's decisions on the app findings, built with tests and passing on
real servers (run 50000419019):

- **Python apps choose their version:** 3.12, 3.13 (default) or 3.14,
  official standalone builds, pinned and checksum-checked. Tested: Django
  on 3.13, FastAPI on 3.14, a Flask app moved from 3.13 to 3.12 (packages
  installed again in the same job; terminal and "Run now" follow).
- **Node.js 26 added, 24 the default, 20 retired:** NestJS tested on 26; a
  new app on 20 is refused; apps already on 20 keep running with a warning.
- **Apps made before keep working:** a Python app made by 1.0.0-beta.1
  keeps the server's Python and its installed packages through the
  upgrade, changes its other settings, then moves to 3.13 when asked.
- **Notes:** the App page says variables reach only the app (use `.env`
  for terminal and cron commands); help recommends PyMySQL.

Found on the way and fixed: a new Python site's starter environment was
made with the server's Python, not the one chosen.

**The rare Nginx start failure, explained:** the web stack install was run
20 times (10 on each Ubuntu, run 50014354281), recording every program on
port 443. One machine failed, and only that one ran GitHub's own
`outbound-proxy` on 127.0.0.2:443, which keeps Nginx off port 443 on every
address. So it is the GitHub test machine, not the panel. The tests now stop
that program before installing, as they already did for the Apache and
MySQL that GitHub machines come with; 20 more installs then all passed
(run 50015667145), one of them after stopping that program. Found on the way and fixed: the panel's
new "port in use" message did not appear on Ubuntu 22.04, whose Nginx calls
the error "Unknown error"; it now names the program there too.

**ARM (arm64):** the full server test and every kind of app now run on
GitHub's arm64 Ubuntu 22.04 and 24.04 machines too, and pass. They run with
every full run while the repository is public.

**Upgrade from beta.2** (the release on the test server) is now tested on
both Ubuntus, and keeps everything.

**Rolling back:** an app moved to a new Python or to Node.js 26 does not
run on an older panel version until the panel is updated again.

One bug found and fixed: a site's home folder belongs to root (this keeps
SSH and SFTP users locked in), so tools that save settings there, such as
Laravel's `tinker`, failed. Each site now has its own `~/.config`,
`~/.cache` and `~/.local`.

## Browsers, a small VPS and every version (17 December)

The full run now also covers (run 50063384026, commit `379f6e5`, all 27
jobs passed):

- **Firefox and Safari:** every page, for every role, on desktop and
  phone, is opened in Chrome, Firefox and WebKit (the engine behind
  Safari), with the same checks: script errors, error messages, broken
  text, sideways scrolling, accessibility. All pass in all three.
- **A 1 GB VPS:** the whole VM test (reboot, completely full disk, memory
  running out, a PHP site with its database, a Python app and a Node.js
  app) runs on a 1 GB machine as well as a 4 GB one, on both Ubuntus.
  All pass.
- **Every app on every version:** each kind of app is deployed on every
  version the panel offers, on both Ubuntus: Node.js 22, 24 and 26;
  Python 3.12, 3.13 and 3.14; PHP 8.2, 8.3 and 8.4 (with 8.1 in the
  server test). All pass.

Found and fixed:

- ★ **The panel did not always start on a completely full disk.** After
  a reboot with no room left at all, its database could not open, so the
  panel kept failing to start, just when it is needed to find what
  filled the disk. Earlier runs passed only because the room happened to
  be free. On Ubuntu 22.04, systemd itself also needs a little room to
  start the panel in its sandbox. The panel now keeps 8 MB in reserve; a
  start-up step releases it on a full disk before the panel starts, and
  the panel keeps it again once there is room. The VM test now always
  starts the panel with no room left, then reboots with the disk full.
- A rollback to an older release must still start: the new start-up
  step never stops the panel from starting (caught by the upgrade test).
- Test fixes (no product change): Firefox refused to start as root
  inside another user's home folder, so the browsers now run as a normal
  user; the first page in a freshly started WebKit was sometimes checked
  while it was still fading in, so pages are now checked once they have
  settled; the version test moved a Laravel app from PHP 8.4 down to 8.3,
  which Composer rightly refuses (packages installed for a newer PHP do
  not run on an older one), so it now only moves up.
- GitHub's own network proxy, now on more of its test machines, is
  stopped by the tests so Nginx can use port 443; the tests now also undo
  its DNS steering, so downloads from GitHub go direct.

## How it was tested

| Area | What was done | Result |
|---|---|---|
| Inventory | Listed every page, button, server route, agent action and command | Every item has at least one test |
| Permissions | Every server route tried as owner, admin, site manager, viewer, signed out, with a forged request, and on another person's site | No permission bugs |
| Odd input | Automatic random input ("fuzzing") for every check of typed text: domains, file paths, cron, SSH keys, firewall, Fail2ban, redirects, visitor logs, archives, versions. Several hundred million inputs in all | Bugs fixed; no crash in the final runs |
| Screens | A robot browser opened every page for every role on desktop and phone, and filled all 305 forms with empty, very long, foreign-language, code-like and path-like text | Issues fixed; all 162 page views pass |
| Settings | Every combination of site settings checked by the real Nginx (1,728), every PHP pool setting by the real PHP (108), every cron schedule by the real cron, backup schedules through a whole year in 7 time zones | Bugs fixed; all combinations pass |
| Robot user | A robot clicks through random sequences (create, change, back up, delete, users and roles) and checks 10 promises after every step. About 2,200 sessions, about 90,000 steps | 1 bug fixed; no broken promise since |
| Failures | The panel or its background helper stopped in the middle of every job; full disk; downloads tampered with; two people doing things at the same moment | Bugs fixed; every job ends cleanly and can be retried |
| Real servers | Ubuntu 22.04 and 24.04 × PHP 8.1 to 8.4, with and without HTTPS, WordPress, moving between PHP versions | Bugs fixed; passed on 9 December |
| Security | Hostile text in every field, links that point outside a site, forged requests, sign-in limits, known faults in the code libraries used | Bugs fixed; nothing open |
| Load | 100,000 files in one folder, a month of a busy site's visitor log (1 million lines) | Fast; numbers in `docs/resources.md` |
| Upgrade | Install 1.0.0-beta.1, upgrade, roll back, upgrade again | Bugs fixed |

## Bugs found and fixed

### Websites and files

- ★ An upload cut off half way (browser closed, connection lost) replaced
  the file with the part received, so a website could be left with half a
  file. Now the old file stays until the whole upload has arrived.
- An upload could replace a file with the same name that someone created
  while it was running, without "replace" being ticked.
- A helper stopped in the middle of an upload left a hidden temporary file
  of up to 4 GB that nobody could delete. It is now cleaned up after a day,
  and only the panel's own temporary files are ever touched (an earlier
  version of this fix also hid a site's own files with a similar name).
- ★ Changing a site's PHP version took the site down ("502 Bad Gateway").
  phpMyAdmin had the same fault.
- ★ "Remove WordPress" could be called on any site and would empty a
  static, Node.js or Python site's files. It now only works where WordPress
  is installed.
- A full disk showed "Something went wrong" instead of "the disk is full".
  Making a zip or pushing a staging site onto a full disk blamed the wrong
  thing too.
- Downloading a missing folder as a zip gave a server error.
- Redirects typed with certain codes (such as `%41`, or ending in a space)
  changed on the next save; ones saved on beta.1 with `%25` stopped every
  later change to that site after the upgrade.
- Some international domain names could not be typed back in.
- A website with the internal name `skpimp` or `skppma` (from domains such
  as `sk.pimp`) would have lost its database logins every time the panel
  restarted.
- A staging copy could be made of a site being deleted.

### WordPress

- "Update all" failed when one plugin or theme was newer than wordpress.org
  knows.
- The plugin list and updates failed after the first one-click sign-in.
- The site link shown in the panel is now only ever a normal web address.

### Backups and schedules

- ★ A deleted website stayed in backup plans; a new site that got the same
  number was then backed up by a plan nobody chose for it.
- ★ Rolling back to 1.0.0-beta.1 after this release would have stopped
  every scheduled backup. Database changes now only ever add, never remove.
- A backup planned in the hour the clocks skip ran at the wrong time or not
  at all.
- Running a backup plan while it was being deleted gave a server error.

### Cron jobs

- Commands with `\%` were cut by cron and never ran.
- A very long command broke every cron job of that site; a command of 851
  to 862 characters saved on beta.1 would have stopped after the upgrade.
- Some schedules were accepted but then refused by cron.

### Security

- ★ Firewall "block" rules were placed after the "allow" rules, so they
  never blocked anything.
- ★ Blocking an address that already had an "allow" rule was silently
  skipped, while the panel said "blocked".
- ★ A Fail2ban never-ban address could carry hidden line breaks that wrote
  extra lines into Fail2ban's settings (which run as the system
  administrator). The firewall page allowed a similar address.
- ★ Two-step sign-in: many code guesses sent at the same moment could get
  past the 5-tries limit, and a locked account could still finish signing
  in with a code prompt opened before the lock.
- When an alert to Telegram, Slack, Discord or a webhook failed, the error
  message showed the secret part of its address.
- A known fault in a code library (published this month) let crafted domain
  names use a lot of processor time. Updated to the fixed version.
- Resetting someone's two-step sign-in wrote a second, wrong activity entry.

### Updates and certificates

- ★ "Roll back" after a failed update switched to the failed version and
  left the panel down.
- If the panel stopped in the middle of an update or roll back, the switch
  back to the working version could be skipped.
- When Let's Encrypt was down, getting or renewing a certificate retried
  for 30 minutes and blocked every change to that site. It now gives up
  after about 15 seconds and tries again 12 hours later.
- The nightly malware scan skipped a night if the background helper was
  restarting at that minute.

### People and screens

- Changing the password of a user another admin had just deleted gave a
  server error; deleting twice recorded two deletions.
- "Repair every site" and "Install dependencies" did the wrong thing when
  the background helper stopped half way.
- Screens: non-admins saw an error on the overview page; about 70 activity
  entries showed internal names; pages scrolled sideways on phones; faint
  grey and coloured text was too light to read; some lists, tables and
  charts could not be used with a keyboard or screen reader; dialogs were
  cut off inside cards; the Updates page showed a raw error; two error
  messages could end in half a letter with international domain names.
- Visitor stats got 8 times faster with the same results.

## Decisions made while the owner was away

These were judgement calls. Each picks the safer choice for customers'
data and security.

- A firewall block rule goes before all allow rules, and must be confirmed
  like turning the firewall on (it is undone after 60 seconds otherwise).
- Cron commands are limited to 850 characters, with a clear message.
- A backup planned in a skipped hour runs when the clocks jump.
- Database changes in later releases only add, so rolling back always
  works.
- If only the removal of old backups fails, the backup still counts as done
  and the next run removes them.
- A cut-off WordPress install keeps its database; installing again with
  "replace existing files" uses it.
- An extract that stops part way keeps the files already unpacked, as
  unzip does, and says so.
- The nightly malware scan does not catch up if the panel was down for the
  whole hour (backups do catch up).
- After a failed SSH port change, the firewall opening for the new port
  stays; removing it could remove a rule the owner made.
- The web router library was updated (5.1 to 5.5) to keep known faults out,
  even though the panel did not use the faulty parts.
- The background helper does not itself refuse the internal names `skpimp`
  and `skppma`; the panel never gives them out. Refusing them would make
  any existing site with such a name unmanageable.

## Known limits

- With Ubuntu's default limit of 1,024 open files, one server holds about
  500 websites (Nginx keeps two log files open per site).
- If the panel's `secret.key` file is lost, saved secrets (backup places,
  alert channels) can no longer be read: restore it from a backup.
- A website folder on a network drive (NFS) refuses some uploads with an
  error rather than risking a file.
- An update cut off by a power failure in the half minute between switching
  and the health check is not rolled back by itself.

## For the owner

- **Decide the GitHub budget** (see Release status).
- **App decisions (Python version, Node.js 20, app variables, PyMySQL,
  gunicorn line):** done as you approved on 17 December; see "Python and
  Node.js versions".
- **Change the Virtualizor and VNC passwords** that were shared in chat.
- **Set root SSH to key-only**, after checking that signing in with the key
  works.
- **Keep a copy of the SSH key** (`id_ed25519`) somewhere safe.
- Idea, not built (new feature): an alert when a certificate could not be
  renewed. Today it shows on the site's HTTPS card and in the security
  score from 14 days before the certificate ends.
