# Complete testing before 1.0: plan and log

Owner away 9–14 December 2026. Work runs in blocks that start on their own,
one every 5 hours from Wednesday 9 December 19:00 IST, until the final
report on Monday 14 December. Each block reads this file first and updates
the log at the end.

## Goal

Every feature tested from every angle, every bug fixed properly, and a
build `1.0.0-beta.2` from a full-CI-green commit, with a report the owner can
show to product managers.

## Decisions while the owner is away

I act as the product owner, with these rules:

1. Behaviour and screens stay as they are. A bug is fixed; a feature is not
   redesigned.
2. Every bug gets a test that fails first, then the smallest clean fix that
   removes the cause (no special cases, no patches), then all checks.
3. When the right behaviour is unclear, pick the safer choice for the
   customer's data and security, write down why in the log, and list it in
   the report under "decisions made".
4. A change that needs the owner (pricing, licence, signing keys, removing a
   feature, a new feature) is written down, not done.
5. Never: touch the owner's VPS, use passwords shared earlier, open a pull
   request, publish a release, skip or weaken a test, or suggest
   do-release-upgrade.

## Budget

GitHub Actions: about 670 free minutes left in December (1,330 of 2,000 used
by 9 December). The owner said to use all of it for this testing. The budget
is $0, so CI stops working once the 2,000 are used: always keep enough for
the final full run on Monday (about 70 minutes), and add up the minutes used
in the log after every run. Cancel automatic push runs; run single jobs where
one job is enough.

**10 December, block 3: the free minutes are used up.** Adding up every job
in this repository since 1 December gives 1,981 minutes (1,327 before
testing started, matching the 1,330 above). The earlier log entries
under-counted. No more GitHub Actions runs until the owner decides: either a
small spending budget (a full run is about 80 minutes; Linux minutes cost
about $0.008 each, so a full run is about $0.65 and $5 covers several), or
wait for the free minutes to reset on 1 January. GitHub confirmed it on
the next push: "The job was not started because ... your spending limit
needs to be increased." Until then: local checks
only, and no 1.0.0-beta.2 build on Monday (the rule is: release only from a
commit with a green full run).

## What is tested

| # | Area | Method | Done when |
|---|---|---|---|
| T1 | Inventory | List every API route, agent operation, page, button and command; coverage per package | `docs/testing/inventory.md` exists; untested code listed |
| T2 | Permissions | Every route × owner, admin, site manager, viewer, signed out, bad CSRF, another site's id | Table test over all routes passes |
| T3 | Inputs | Go fuzzing of every validator and parser (domains, paths, cron, SSH keys, firewall, Fail2ban, stats log, archives, configs); 10+ minutes each | No crash or wrong acceptance |
| T4 | Screens | Playwright: every page, desktop and phone; empty, long, Unicode and hostile input in every form; no console errors | Script and screenshots pass |
| T5 | Settings | All-pairs over PHP settings, backup plans, cron, firewall rules, alert rules; full matrix where small | All combinations pass |
| T6 | Robot user | Random sequences of actions (create, change, back up, restore, delete, roles) with invariant checks after each step, thousands of runs | No invariant broken |
| T7 | Failures | Kill panel or agent at every step of every job kind; full disk; agent down; failed or tampered download; two actions at once; race detector under stress | Every job ends cleanly and can be retried |
| T8 | Real servers | Ubuntu 22.04 and 24.04 × PHP 8.1–8.4 × site type × SSL state, plus the flows the inventory shows untested | CI green |
| T9 | Security | Stored script injection in every text field, path and link escapes, CSRF, rate limits, govulncheck, npm audit | Nothing found open |
| T10 | Load | 50 sites, huge folders, a million-line access log, a year of metrics, memory peaks | Numbers in `docs/resources.md` |
| T11 | Upgrade | 1.0.0-beta.1 with every site type → new build; rollback; forced upgrade | CI green |

## Schedule

| Day | Blocks | Work |
|---|---|---|
| Wed 9 | 1 | T1 inventory; start T2 |
| Thu 10 | 2–6 | T2 permissions; T3 fuzzing; T4 screens; T5 settings |
| Fri 11 | 7–11 | T6 robot user; T7 failures; fixes; full CI #1 |
| Sat 12 | 12–16 | T8 real-server matrix; T9 security; T10 load; T11 upgrade; fixes; full CI #2 |
| Sun 13 | 17–21 | Fix everything open; rerun T2–T11; full CI #3 |
| Mon 14 | 22 | Report, build 1.0.0-beta.2 from the green commit, upgrade steps |

## How each block runs

1. Schedule the next block (5 hours after this one started), first thing.
2. Read this file and the log below; continue the first open item.
3. Work at most about 4 hours.
4. Before stopping: all checks pass, commit and push, cancel the automatic
   push run, add a log entry (what was done, bugs found and fixed, next step).

## Log

- **Wed 9, before block 1.** Plan approved by the owner. VPS reinstalled
  and running 1.0.0-beta.1 (panel 40 MB, agent 29 MB). This machine has no
  KVM and no systemd: real-server tests run in CI unless a slow emulated VM
  proves usable.
- **Wed 9.** Owner: use all free CI minutes for testing (keep the final
  run's 70 minutes in reserve).
- **Wed 9, block 1.** Done: T1 inventory, T2 permissions, T3 fuzzing;
  T4 screens mostly done.
  - T2: every route tried as owner, admin, site manager, viewer and signed
    out; no permission bugs.
  - T3: fuzz tests for domains, redirects, site configs, cron lines and
    schedules, firewall rules, all 48 agent requests, archive extraction,
    SSH keys, versions and visitor-log lines. Bugs found and fixed:
    - Cron jobs with `\%` were cut by cron and never ran; commands over
      998 characters broke the whole crontab; `5/10`, `+5` and `@DAILY`
      were accepted but refused by cron.
    - Firewall block rules were added after the allow rules, so they never
      blocked anything. IPv6 addresses with a zone were accepted.
    - Redirect paths with `%41` or a trailing space changed on the next save.
    - Some odd international domains could not be typed back in.
    - Version numbers accepted invalid forms (leading zeros, empty parts).
  - T4: a browser crawl (test/browser) opens every page for each role on
    desktop and phone. Fixed: non-admins got the server overview with a
    "no permission" error; ~70 activity entries showed raw names; tooltips
    made phone pages scroll sideways; wide tables not reachable by
    keyboard; red buttons' text too faint. Only dev-machine messages remain
    (no root, no MariaDB here).
  - Decisions made: a block rule goes before all allow rules and, while the
    firewall is on, must be confirmed like turning the firewall on (undo
    after 60 s otherwise). Cron commands are limited to 850 characters, with
    an exact check and a clear message. Redirect paths containing `%XX`
    after decoding or ending in a space are refused (only the owner's test
    VPS could have such a redirect). Danger buttons use the darker red.
  - CI minutes used this block: 0 (about 670 left).
  - Next: run the crawl in the CI integration job (real root, real
    services), then T5 settings combinations.
- **Wed 9, between blocks 1 and 2.** T4 finished, T5 mostly done, T6
  started.
  - T4: the crawl now runs in CI on both Ubuntu versions; a forms test
    (test/browser/forms.mjs) fills every form with empty, long, Unicode,
    markup and path values, all fields together and one at a time, on full
    runs on 24.04. Fixed: dialogs opened inside a card were clipped by the
    card (the checkbox in them could not be clicked).
  - T5, with the real tools: every Nginx site setting combination is checked
    by `nginx -t` (kind × www × HTTPS × no-index × aliases × redirects × PHP
    × IPv6), 108 PHP-FPM pool combinations by `php-fpm -t` on every installed
    PHP, about 6,700 cron schedules by the real cron, every firewall rule
    shape by the real ufw (add, read back, delete). Backup schedules: 192
    plans run through all of 2026 in 7 time zones with clock changes.
    Bugs fixed:
    - A backup planned in an hour the clocks skip showed one time and ran at
      another (or not at all in some zones). Now it runs when the clocks
      jump, and the screen shows that time.
    - WordPress "Update all" failed when one theme or plugin was newer than
      wordpress.org knows ("version higher than expected"). Now only what
      has an update is updated.
    - WordPress plugin list and updates failed after the first one-click
      sign-in link: the panel's own sign-in helper is a must-use plugin,
      which WP-CLI reports differently (found by the real-server CI run).
    - The WordPress site link on the panel came straight from the site's
      settings; now only an http(s) address is shown.
  - T6: a robot user (internal/api/robot_test.go) does random sequences of
    site, alias, cron, redirect, user, role, password, two-step sign-in and
    backup actions, checking after every step: no server error, activity log
    chain intact, no address served by two sites, every listed site opens,
    every member sees exactly their sites and is signed out after a role
    change or removal, no plan or account names a deleted site, no job left
    running, no broken database links. 8 runs in every CI run; long runs
    locally. Bug found and fixed:
    - A deleted site stayed in backup plans. The plan could not be saved
      again, and a new site that got the same number was backed up by a
      plan nobody chose for it. Plan sites now live in their own table
      (database step 2) and a deleted site leaves every plan.
  - Decisions made: the forms test runs only on full runs on 24.04 (about
    20 minutes). A backup in a skipped hour runs at the clock jump. The
    Ubuntu mirror failure in one CI run was outside our code (a retry
    passed). Redirect targets with non-ASCII letters must be percent-encoded
    (as browsers send them). On upgrade, a plan keeps only sites that still
    exist.
  - CI minutes used: about 100 (about 570 left before the full run of
    2507d63).
  - The screen crawl on real servers (pages with real logs, Fail2ban
    counts, changed files and visitor stats) found: faint grey text and
    words in status colours (log levels, error messages, failed steps,
    upload states) too light to read; the log and changed-files lists not
    reachable by keyboard; chart bar labels screen readers could not use;
    the Updates page showing a raw lookup error when the update server has
    no channel yet. All fixed: faint grey slightly darker, words use the
    darker status shades (icons keep the bright ones), update check errors
    in plain words.
  - The robot user passed 500 sessions (20,000 random steps) twice. Its
    people now sign in from their own addresses: from one address, the
    sign-in limit (10 password checks per 30 seconds) rightly stopped it.
  - Known limit for the report: Nginx opens two log files per site when it
    loads, so with Ubuntu's default limit of 1,024 open files a server
    holds about 500 sites. The real-server test now checks the 1,728 Nginx
    combinations in batches of 200.
  - CI minutes: about 135 more (three full runs and cancelled push runs);
    about 435 left before the full run of b61b0b9.
- **Wed 9, block 2.** Done: T7 failures.
  - The panel is stopped at every agent call of every sites, backup and
    security job (create, change, redirects, repair, web stack, WordPress
    install, update and removal, staging copy and push, app dependencies,
    delete; site backup, plan run, restore, destination check; scans,
    Fail2ban, updates). After the restart the job reads "interrupted", the
    sites are working, and the same action works again.
  - The agent stops at every call of the same jobs: the job fails with a
    reason, nothing is left "creating" or "deleting", and the action works
    once the agent is back. Every route was called with the agent down: 36
    say "agent not responding", none gives a server error.
  - Tampered downloads: Node.js, restic, phpMyAdmin and WP-CLI are refused
    when the checksum does not match, and nothing is written.
  - Two actions at once: 16 actions (site add, change, delete, redirects,
    cron, repair, repair all, staging, disk usage, backup, plan run, plan
    and destination delete, scan, user change and delete) in every pair,
    one after the other while the first job runs and both at the same
    moment, each followed by the robot's checks. Passed 100 times and 20
    times with the race detector.
  - Bugs found and fixed:
    - A full disk showed "Something went wrong"; it now says the disk is
      full and what to delete.
    - "Repair every site" said everything matched when the agent stopped
      while checking phpMyAdmin; it now reports phpMyAdmin as not repaired.
    - "Install dependencies" restarted an app the owner had stopped if the
      agent stopped while checking it; it now stops with the error.
    - A staging copy could be created of a site being deleted (server
      error), and a push was accepted from a staging copy already deleted.
    - Changing or resetting the password of a user another admin had just
      deleted gave a server error or handed out a password for nobody;
      deleting twice recorded two deletions. Now "not found".
    - Running a backup plan as it was deleted gave a server error. Any
      change that refers to something deleted a moment before now says so
      and asks to reload.
  - Decisions made: a cut-off WordPress install keeps its database; the
    retry with "replace existing files" uses it. If only the removal of
    old backups fails, the backup still counts as done (the next run
    removes them) and the log says so. A full disk answers 507.
  - The full CI run of b61b0b9 passed every job. CI minutes: about 60
    more (that run and cancelled push runs); about 375 left.
  - Next: T8 real-server matrix.
- **Thu 10, block 3.** Done: T8 real servers, T9 security, T10 load,
  T11 upgrade and rollback.
  - T8: on Ubuntu 22.04 and 24.04 the panel installs PHP 8.1, 8.2, 8.3 and
    8.4, serves a site on each over HTTP and HTTPS, installs WordPress on
    8.4, moves a site between versions and back, and moves phpMyAdmin to
    the newest PHP. A new step calls the routes no other step called
    (folder ZIP, cron preview, malware schedule, recent files, log
    sources, alert channels with a real webhook, support bundle, every
    one-click security fix, two-step reset).
  - T9: the browser crawl runs with hostile text in file names, web
    server logs, the system log, a failed login and a plugin name; the
    strict page policy blocks any script. ZIP and compress never follow a
    link out of the home folder. CI now fails on serious npm advisories
    (none today); govulncheck runs in CI.
  - T10: visitor stats for a month of a busy site (a million log lines)
    take 7 s and 27 MB; a folder of 100,000 files opens in 0.1 s and is
    deleted in 1 s. Numbers are in `docs/resources.md`.
  - Bugs found and fixed:
    - Changing a site's PHP version left the site down ("502 Bad
      Gateway"): both versions used the same socket and the old version
      deleted it. Each version now has its own. phpMyAdmin had the same
      fault when it moved to a newer PHP. Existing sites are fixed by the
      repair that runs after the update.
    - `skpanel update rollback` after a failed update switched to the
      failed release and left the panel down. It now goes to the older
      release, and stays on the current one if the older one is not
      healthy.
    - Visitor stats spent 82% of their time on the bot check; now 8 times
      faster with the same results.
    - Downloading a missing folder as a ZIP gave a server error; it now
      says the folder was not found.
  - T11: the upgrade test installed this commit and upgraded it to itself.
    It now installs the real 1.0.0-beta.1 build (as on the test VPS),
    upgrades it with install.sh and checks PHP again after the repair that
    follows the update rewrote the site. The real-server test also runs
    `skpanel update rollback`.
  - Decisions made: an update cut off by a power cut in the half minute
    between switching and the health check is not rolled back by itself
    (it needs a power cut and a broken release at the same moment; every
    release passes CI first). Database changes in later releases must only
    add, so a manual rollback keeps working. Load tests run on demand
    (`SKPANEL_LOAD_TEST=1`), not in every CI run.
  - CI: five push runs (about 290 minutes). In the last full run (e4dc4ee)
    every job passed except the two real-server jobs, which stopped at a
    mistake in the new test step itself (log sources are named `nginx`,
    not `nginx.service`); fixed in 29d77c4, not yet run. Everything before
    that step passed on both Ubuntu versions, including the PHP version
    moves, phpMyAdmin on PHP 8.4, the ZIP fix and the upgrade from
    1.0.0-beta.1. GitHub now refuses to start jobs: the December free
    minutes are used up (see Budget).
  - Fuzzing: all 11 fuzz targets ran 7 minutes each (5 to 50 million
    inputs per text check). No crash. The archive-extract target stopped
    with Go's own "context deadline exceeded" when its time ran out, with
    no failing input saved; a second 6-minute run passed.
  - Reading the real-server steps that have not run yet against the
    routes found one more bug: resetting another person's two-step
    sign-in from the panel also wrote a second activity entry by "cli"
    from "local". Fixed (2b774fe); the entry is now only under the person
    who did it.
  - Race detector reruns after this block's fixes: the robot user ran 668
    sessions (about 26,700 random steps) in 90 minutes with no broken
    promise and no data race (the run stopped at its time limit, not on
    an error); "two actions at once" passed 20 times in a row.
  - Next: local work only (no GitHub runs) until the owner decides on the
    budget: T6/T7 reruns under the race detector, fuzzing for longer,
    reading the code paths the real-server test cannot reach yet.
- **Thu 10, block 4.** No CI (minutes used up). Done: the last two
  inventory gaps, read against the code.
  - WordPress removal had never run on a real server. Reading it found a
    bug: removal empties the site's public folder, and the API accepted
    it on any site (the screen offers it only where WordPress is), so a
    direct call could empty a static, Node.js or Python site. It now needs
    WordPress installed by the panel or found on a PHP site, as the
    WordPress tab decides (858084e). The real-server test now removes
    WordPress on the PHP 8.4 site and checks that the files and the
    database are gone, the site still runs PHP, and a second removal is
    refused. A removal cut off half way can be started again (databases
    are dropped with IF EXISTS).
  - Same check on the other actions only the screen hides: staging push,
    app start, stop, logs and dependencies, File Manager deletes. All are
    refused on the wrong kind of site. Deleting a site's `public` or
    `logs` folder only affects that site (Nginx logs live in
    /var/log/nginx, PHP pools start in /).
  - Backups: restore and browse check that the snapshot carries the
    site's own tag, so one site cannot read or restore another site's
    backup ("belongs to another site"). Restore only writes inside the
    site's home.
  - Fuzzing, 10 minutes per check (all 11): no crash. Between 0.4 million
    (archive extraction) and 77 million (cron schedules) inputs each.
  - Coverage of the unit tests: 65.8% of all Go statements. Lowest:
    `cmd/skpanel` 3% (start-up wiring, run by the real-server tests) and
    `internal/release` 24% (the publishing side; the checks a server makes
    on an update are in `internal/updater`, 79%). Combined with the
    real-server tests needs a CI run.
  - Checks: make lint, go test -race ./..., web typecheck, lint, format
    and build, shellcheck: all pass.
  - CI minutes: 0 (GitHub refuses jobs).
  - Next: local only until the owner decides on the budget. The real-server
    steps written since 29d77c4 (cron preview to two-step reset, WordPress
    removal) wait for the next CI run.
- **Thu 10, block 5.** No CI (minutes used up).
  - The real-server steps that have not run yet (alert webhook, support
    bundle, one-click security fixes, two-step reset) were checked line by
    line against the routes: paths, answers and status codes match. The
    WordPress removal runs on the PHP 8.4 site, so the later folder ZIP
    step (which expects WordPress files on the main site) is not affected.
  - All unit tests pass as a normal (non-root) user too.
  - npm audit: no known problem. govulncheck cannot reach its database
    from this machine (blocked), so it waits for CI.
  - Go updated from 1.26.11 to 1.26.12 (patch releases only fix bugs and
    security problems; the release notes could not be read from here).
    Lint, the race detector suite and both builds pass with it.
  - Certificate renewal had no test. A test that renews while Let's
    Encrypt is down found a bug: the certificate library retries a down or
    busy Let's Encrypt every 10 seconds until the job's 30-minute limit,
    and the site cannot be changed meanwhile (for a manual "Get
    certificate" too). It now gives up after 4 retries (about 15 seconds)
    with Let's Encrypt's own message; renewal tries again 12 hours later.
    The same test checks that renewal starts only for Let's Encrypt
    certificates that end within 30 days (not custom ones), and that a
    failed renewal keeps the site on HTTPS with the reason shown.
  - Two error messages (certificate error, update error) were cut by
    bytes and could end in half a letter (international domain names);
    both now use the shared cut that keeps whole letters.
  - Decision made: the wait while Let's Encrypt checks a domain is left as
    it is (it normally takes seconds; the job limit of 30 minutes stops a
    stuck check).
  - For the owner (not done, new feature): an alert when a certificate
    could not be renewed. Today it shows on the site's HTTPS card and in
    the security score (14 days before it ends).
- **Thu 10, block 6.** No CI (minutes used up). Every background task was
  checked for a test of its own, as certificate renewal had none.
  - Nightly malware scan: it had no test. The new one found a bug: the
    night was marked as done before the scan started, so if the agent was
    not answering at that minute (a restart, an update), that night was
    skipped. Now the night counts only once the scan has started, a scan
    is already running, the server has no websites, or ClamAV is not
    installed (so the security check, which searches every site's files,
    still runs at most once a night).
  - Checked and fine: phpMyAdmin sign-in clean-up (the agent side has a
    test; the panel side only drops expired entries), country database
    update (tested in the agent; only a real country database is used),
    the panel's 10-minute clean-up (each part has its own test), backup
    schedule (a plan due today still runs later that day if the panel was
    down at its time; a plan that cannot start is recorded as failed and
    alerts).
  - Decision made: the nightly scan does not catch up after its hour (a
    panel down for the whole hour skips one night; backups, which matter
    more, do catch up).
- **Fri 11, block 7.** No CI (minutes used up).
  - Every outgoing network call has a time limit (email and webhook
    alerts, downloads, update checks, Let's Encrypt, backups to another
    server: a dead SSH link is dropped after about 90 seconds). Email
    addresses are compared without regard to capital letters.
  - Bug found and fixed: a manual rollback to 1.0.0-beta.1 after this
    release would have broken backups. Database step 2 (written on
    Wednesday for "a deleted site leaves every plan") moved a plan's sites
    into a new table and removed the old column; a rollback keeps the
    database, and beta.1 then fails with "no such column: p.site_ids", so
    the Backups page shows an error and scheduled backups stop. This broke
    the rule set in block 3 (later database steps only add). Step 2 now
    keeps the column and adds a database rule that removes a deleted site
    from every plan, so beta.1 also benefits after a rollback, and there is
    no second copy of the list to get out of step. Checked by running
    beta.1's own backup code on a database upgraded by this release: before
    the fix it failed with that error, after it reads the plan with the
    right sites.
  - New tests: every table and column of the 1.0 schema must still exist
    after the later steps (fails on any step that removes or renames one);
    the CI upgrade test now makes a backup plan on beta.1, upgrades, rolls
    back with `skpanel update rollback`, and checks beta.1 still lists the
    plan with its site and the site still serves (runs with the next CI).
  - Decision made: database steps never remove or rename; something no
    longer used stays until a release that cannot be rolled back to the
    one that needed it.
- **Fri 11, block 8.** No CI (minutes used up). A full code review of
  every change since 1.0.0-beta.1 (8 findings), each checked by hand.
  - Bug fixed: a cron job saved on beta.1 with a command of 851 to 862
    characters would stop running after the upgrade (the agent now checks
    the real crontab line limit; the panel still asks new commands to be
    at most 850 characters).
  - Bug fixed: if the panel was stopped in the middle of an update or a
    rollback, the switch back to the working release could be skipped. The
    switch back now always finishes.
  - Bug fixed: a redirect saved on beta.1 whose path was typed with %25
    (for example /promo%2520old) or ends with %20 made that site refuse
    every later change after the upgrade, certificate renewal included.
    Saved paths are now kept exactly as saved and never decoded twice, so
    the two rules that refused them are gone.
  - Bug fixed (found by trying the real ufw program): blocking an address
    that already had the exact same "allow" rule was skipped by ufw
    without an error, and the panel said "blocked". The panel now says
    which rule lets it in and asks to remove that first; blocking an
    address that is already blocked does nothing and succeeds.
  - Checked, no change: phpMyAdmin right after an upgrade (the automatic
    repair after every update moves it to the new socket within seconds,
    and back after a rollback); PHP keeps working after a rollback (the
    CI upgrade test now also checks PHP pages after the rollback).
  - Decisions made, no change (minor): a rare message when two people
    delete and add at the same moment says "deleted a moment ago" even
    when something was just added (it still says reload and try again);
    the update check's "no channel yet" message (the update library gives
    no other realistic error there); the (i) tooltip closes when the mouse
    leaves even if it has keyboard focus (usual tooltip behaviour).
  - Minutes used: 0. Next: block 9 checks site creation and deletion
    under failure (agent stopped half way, disk full) and the file
    manager's limits.
- **Fri 11, block 9.** No CI (minutes used up). File manager under
  failure: uploads cut off, two people at once, full disk, archives.
  - Bug found and fixed (serious): an upload cut off part way (browser
    closed, connection lost, or a file over the 4 GB limit) replaced the
    file with the part received. Uploading a new index.php and losing the
    connection half way left the website with half a file. The agent now
    passes the upload to the file worker with an end mark, and the worker
    throws the upload away when the mark is missing. Tested through the
    agent and in the worker; nothing is left behind.
  - Bug fixed: an upload without "replace" checked for an existing file
    only at the start, so a file with the same name created while a long
    upload ran was replaced at the end. The final step now refuses to
    replace.
  - Bug fixed: a worker stopped in the middle of an upload (the agent
    restarting during an update) left a hidden temporary file of up to
    4 GB that the file manager does not show and could not delete, and
    that counted in the site's disk usage. The 6-hourly disk usage walk
    now removes the panel's own temporary files older than a day (no
    upload runs longer than 2 hours).
  - Checked, no change: making a ZIP of a folder into that same folder
    does not include its own half-written file; extracting stops with a
    clear message when the disk is almost full, the archive has more than
    50,000 files or unpacks to more than 10 GB, and each file is written
    whole or not at all; editor saves are refused above 2 MB and when
    someone else changed the file since it was opened.
  - Decision made: an extract that stops part way keeps the files already
    unpacked (as unzip does; on a full disk the message says so and that
    extracting again works).
  - Minutes used: 0. Next: block 10 reads the database pages (create,
    users, passwords, import and export) for the same kind of failures.
- **Fri 11, block 10.** No CI (minutes used up). Databases under failure:
  create, users and passwords, import, export, staging push and restore.
  - Bug fixed: a website whose domain gives the internal id `skpimp` or
    `skppma` (for example `sk.pimp` or `skp.pma`, which pass the domain
    check) would have its database logins taken for the panel's own
    temporary ones (an import's login, a phpMyAdmin session) and deleted
    by the clean-up that runs whenever the agent starts. New sites and
    staging copies now skip those two ids (`sk.pimp` becomes `skpimp2`),
    and the two prefixes are defined once for the panel and the agent.
  - Checked, no change:
    - An import cut off part way is reported as failed, with the message
      that what came before is in the database; its temporary login and
      password file are removed, and anything left by an agent stopped
      mid-import is removed when it starts.
    - Staging push and backup restore replace a database by deleting it
      and loading the copy; both always take a safety backup first and
      name the snapshot that undoes them.
    - Site ids never contain `_`, so one site's databases (`id_name`) can
      never match another site's.
    - Deleting a PostgreSQL database while a website keeps connecting:
      tried 30 times on real PostgreSQL 16 with a client reconnecting
      non-stop; it never failed.
    - A failed export stops the download, so a half file is never saved
      as if complete.
  - Minutes used: 0. Next: block 11 reads cron jobs and app (Node.js and
    Python) start, stop and restart under failure.
- **Fri 11, block 11.** No CI (minutes used up). Cron jobs and apps
  (Node.js, Python) under failure. No bugs found; no code changed.
  - Cron: a change updates the panel's list and the server's crontab in
    one step, so a failed agent call changes neither. "Run now" stops
    after 5 minutes, also stopping anything the command started, and
    keeps the last 64 KB of output. Commands with `'`, `%` or a trailing
    comment run as typed. The log view reads only a regular file owned by
    the site.
  - The `logs`, `tmp`, `public` and `sessions` folders cannot be deleted
    by the site's user (the home folder belongs to root), so cron always
    has its log folder.
  - Apps: start, stop and restart; an app the owner stopped stays stopped
    when its settings change; a crashing app is restarted every 3 seconds
    for as long as it is switched on; it runs with a memory limit, no way
    to gain privileges and the system folders read-only.
  - Reruns under the race detector after this week's fixes: the robot
    user passed 200 sessions (about 8,000 random steps) in 31 minutes;
    "two actions at once" passed 10 times in a row.
  - Minutes used: 0. Next: block 12 checks alerts (email and webhook)
    and the security pages (Fail2ban, SSH settings) under failure.
- **Sat 12, block 12.** No CI (minutes used up). Alerts (email, webhook,
  Slack, Discord, Telegram) and the security pages (Fail2ban, SSH
  settings) under failure. Two bugs found and fixed, each with a test that
  failed first.
  - Bug: when a Telegram, Slack, Discord or webhook alert could not
    connect, the error message held the full address, including the bot
    token or the webhook's secret path. That message is shown on the
    Alerts page and written to the log. Now only the server name is
    shown.
  - Bug: a never-ban address on the Fail2ban page could carry an IPv6
    "zone" (`fe80::1%…`), which may contain line breaks, so extra lines
    could be written into Fail2ban's config file (which runs as root).
    Addresses with a zone are now refused; the firewall page already
    refused them, and both now use one shared check.
  - New test: a failed SSH or Fail2ban change keeps the old setup. If SSH
    rejects the new config, or SSH does not start on a new port (the
    Ubuntu 24.04 socket way), the old files come back and SSH is
    restarted on the old port; if Fail2ban rejects its config, nothing
    changes and the page keeps showing the old values.
  - Decision: after a failed SSH port change, the firewall opening made
    for the new port stays. Nothing listens there, the Firewall page
    shows it as "skpanel: SSH", and removing it could remove a rule the
    owner made for that port.
  - Observed, not changed: if the panel's `secret.key` were deleted, every
    saved secret (backup places, alert channels) could no longer be read.
    That is a restore-from-backup case, not an alerts fault; it goes in
    the report.
  - Also checked: email refuses to send a password over a connection
    without encryption; STARTTLS and TLS need TLS 1.2 or newer; a slow
    channel gives up after 20 seconds and never holds up the others.
  - Minutes used: 0. Next: block 13 starts Saturday's list (T8–T11) with
    what can run here without CI: the security pass (T9) first.
- **Sat 12, block 13.** No CI (minutes used up). T9 security pass again
  on today's code. One dependency fault and one login fault found and
  fixed.
  - govulncheck could not reach its usual database from here, so it ran
    against a copy built from Go's official vulnerability list (updated
    11 December). It found a fault published this month in
    `golang.org/x/net`: crafted domain names use a lot of CPU, and the
    panel calls that code when a site's domain is typed in. Upgraded to
    the fixed version (0.64.0). Without this, CI's vulnerability step
    would have failed Monday's release run.
  - Decision: chi (the web router) was upgraded from 5.1.0 to 5.5.0 too.
    Its three known faults are in parts the panel does not use, but the
    upgrade keeps the faulty code out of the build; same major version,
    and every route test passes. `go mod tidy` also marked `maxminddb`
    as used directly, which it is.
  - Bug: two-step login. Code guesses sent at the same moment could all
    pass the "5 tries per login" check (a test counted 18 to 20 instead
    of 5), and the account lock was only checked at the password step, so
    code prompts opened before the lock still worked after it. Now each
    try is counted in one database step before the code is checked, and
    a locked account is refused at the code step too. The lock check is
    now one shared helper (it was written out three times).
  - Also checked: every change needs the page's CSRF token (compared in
    constant time); sign-in, code and password-confirm steps share the
    per-address limit (IPv6 counted per /64); the first-owner claim
    counts its tries under a lock; npm audit finds nothing.
  - Minutes used: 0. Next: block 14 continues T9 with stored hostile text
    in every form field the browser crawl does not fill.
- **Sat 12, block 14.** No CI (minutes used up). T9 continued: every
  place where typed text leaves the panel. No bugs found; one small
  clean-up.
  - The browser form test already fills every form on every server page
    and site tab, so this block followed stored text to where it is used
    outside the page:
    - Sign-in log read by Fail2ban: the email is quoted (no line breaks)
      and comes after the address, which is always the real connection
      address (never a forwarded header).
    - Downloads: file names with line breaks, control characters or
      invalid UTF-8 are encoded safely in the download header; database
      and support downloads are named from checked values only.
    - Backup places: the SFTP host and user cannot start with `-`, so they
      cannot become `ssh` options; paths, buckets and keys are checked
      before restic sees them.
    - Apps: environment values and the start command must be one line,
      values are quoted for systemd, and the command runs as the site's
      own user.
    - Database passwords go into SQL as text, but the check allows no
      quotes, backslashes or `$`, for MariaDB and PostgreSQL alike.
    - Alert emails: sender and recipients cannot hold line breaks; the
      subject is built from fixed rule names and the server name.
    - Links between sites: Nginx serves a link only when the link and its
      target have the same owner, PHP is held to the site's folder, and
      the real-server test already tries a link to another site's file.
  - Clean-up: the backup folder check built its pattern on every call;
    it is now built once, like the others, and a check the pattern
    already covered was removed. Behaviour is the same.
  - Minutes used: 0. Next: block 15 reruns the fuzz tests (T3) for 10
    minutes each on the checks changed this week (addresses, Fail2ban
    settings, redirects, cron, uploads), then the robot user (T6) again.
- **Sat 12, block 15.** No CI (minutes used up). T3 fuzzing and T6
  robot user rerun on this week's code. No bugs found.
  - New fuzz test: Fail2ban settings the agent accepts never add a
    section or a setting to Fail2ban's config file. Checked that it
    catches block 12's bug: with the old address check it fails at once,
    with today's check it passes.
  - Fuzz runs, all passed: 10 minutes each for the checks changed this
    week (Fail2ban settings, all 48 agent requests, redirects, cron lines,
    site configs), 5 minutes each for SSH keys, cron schedules, visitor
    log lines, domains (two), versions and archive extraction. About 180
    million inputs in all.
  - Also read: PHP settings reach PHP-FPM only as checked numbers; the
    site config test already parses every Nginx file it renders.
  - Robot user: 200 sessions passed in 31 minutes under the race
    detector, after the two-step login and dependency changes.
  - Minutes used: 0. Next: block 16 starts Sunday's list: rerun T2
    (permissions table) and T5 (settings combinations) on this week's
    code, then T7 (failures) for the flows changed this week.
- **Sat 12, block 16.** No CI (minutes used up). Sunday's reruns started
  early: T2 and T5 on this week's code, then a review of every code change
  made since block 8. One bug found and fixed.
  - T2: the permissions test (every route from the real router × owner,
    admin, site manager and viewer), the site-role test and the
    agent-down test pass; none of them is skipped.
  - T5 with the real tools, here instead of CI: this machine has Nginx,
    PHP-FPM 8.3, cron, sshd and MariaDB, so the real-tool tests ran
    against a throwaway site user made the way the agent makes one. Nginx
    accepted all 864 site setting combinations, PHP-FPM all 108 pools,
    cron every schedule the panel accepts; the real cron, MariaDB and SSH
    tests passed. The real ufw test cannot run here (this machine has no
    IPv6 firewall); it runs on real servers in CI. Everything was put
    back afterwards: ufw and `/etc/ssh` from backups, the site user
    removed, MariaDB stopped.
  - Bug (from block 9's fix): leftover upload files are found by the name
    `.skp-tmp-…`. A site's own file with a name starting like that was
    hidden in the file manager, and since block 9 the disk usage scan
    would delete it once it was a day old. Now only names the panel makes
    itself (that start plus exactly 16 hex characters) count, in both
    places. Block 9's test used made-up names; it now uses real ones.
  - Noted, not changed: uploads that must not replace a file use the
    Linux "rename without replacing" call, which ext4, XFS and Btrfs
    (the Ubuntu choices) support; a site folder on NFS would refuse such
    uploads with an error rather than lose data.
  - Minutes used: 0. Next: block 17 reruns T4 locally (the browser crawl
    and forms test against a panel run here) if it can be started without
    systemd; otherwise T7 failure checks for this week's flows.
- **Sun 13, block 17.** No CI (minutes used up). T4 rerun here, against
  a real panel and agent built from today's code. No bugs found.
  - Set-up: the agent ran as root the production way (accepting only
    the panel user), the panel as `nobody`, on Ubuntu 24.04 with this
    machine's Nginx, PHP-FPM and MariaDB; systemd is stood in for, so
    services count as running without starting. Claimed with the claim
    code (no root password used), two throwaway sites created.
  - Browser crawl: all 162 page views pass (every page, owner, admin,
    site manager and viewer, desktop and phone, no script errors or
    broken text). The first try flagged only the Databases page saying
    "MariaDB is installed but not running", which was true; with MariaDB
    started, everything passed.
  - Forms test: 305 forms sent with empty, very long, Unicode, markup,
    path and blank values, all fields and each field alone; nothing broke
    and nothing saved shows as live markup afterwards. The SSH, firewall
    and Fail2ban forms never changed this machine's settings: every
    hostile save was refused by the checks (compared with backups).
  - Cleaned up: sites deleted through the panel (their users, configs,
    databases and crontabs went with them), panel, agent and MariaDB
    stopped, the run folder with its sessions and keys removed.
  - No code changed, so the checks from block 16 (same commit) stand.
  - Minutes used: 0. Next: block 18 checks T7 failures for this week's
    flows on the same kind of local panel: stop the agent mid-upload and
    mid-change, and check each ends cleanly and can be retried.
- **Sun 13, block 18.** No CI (minutes used up). T7 failures for this
  week's flows, on a local panel and agent built from today's code (set
  up as in block 17), with the agent and the panel restarted by a loop
  each time they were killed.
  - Agent killed half way through a 200 MB upload over an existing file:
    the upload says "the panel agent is not responding", the old file is
    untouched, no half-written file is left or listed, and the same
    upload then works. Panel killed the same way: same result, and the
    login survives the restart.
  - Agent killed during a PHP settings change: the job fails with a
    reason, the site shows an error, the PHP and Nginx configs stay
    whole and valid, and saving again applies the change and makes the
    site active. Panel killed during the same change: the job reads
    "interrupted", the automatic repair runs after the restart, and the
    site is active with the new settings.
  - Full disk (a 50 MB disk mounted over a site's folder): uploads, file
    copies, editor saves and extracts say "the disk is full", keep the
    old file and leave nothing behind; the next small upload works.
  - Bug found and fixed: making a zip on a full disk said
    "io: read/write on closed pipe" (a server error) instead of "the disk
    is full". The staging copy had the same flaw: a staging push onto a
    full disk blamed reading the source ("broken pipe") instead of the
    full disk. All three places (zip, staging files, staging databases)
    hand data from one side to the other the same way, so they now share
    one small helper that reports whichever side failed first, and still
    reports a failed source if the other side stopped early. Each place
    has a test that failed before the fix.
  - Cleaned up: site deleted through the panel, disk removed, panel,
    agent and MariaDB stopped, run folder removed; SSH and firewall
    settings match the backups.
  - Minutes used: 0. Next: block 19 continues Sunday's reruns: T6 robot
    user and T3 fuzzing against today's code, then any fixes.
- **Sun 13, block 19.** No CI (minutes used up). T6, T3 and T10 rerun
  on today's code (613bd92, with block 18's fix). No bugs found.
  - T6 robot user: 200 sessions passed in 26 minutes under the race
    detector.
  - T3: all 12 fuzz tests passed, about 58 million inputs: 10 minutes
    each for archive extraction and the 48 agent requests (the code
    changed this week), 4 minutes for each of the others. They shared
    the machine with the robot run, hence fewer inputs than Saturday.
  - T10 load: a folder of 100,000 files lists in 0.07 s, zips in 0.2 s
    and deletes in 0.8 s; a million-line access log in 6.5 s with a
    29 MB peak. Same as `docs/resources.md`, so the hidden upload files
    (block 16) cost nothing measurable.
  - Read, after block 18's bug: every other place where one program's
    output feeds another (database exports, the file worker) reports
    the failing side correctly. A backup restore checks free space
    first, unpacks beside the site and only then swaps folders, so a
    full disk during a restore leaves the live site as it was.
  - No code changed, so block 18's checks (same commit) stand.
  - Minutes used: 0. Next: block 20 reads every change made this week
    once more as a whole (diff since 1.0.0-beta.1) for anything the
    tests would not catch, then starts the report draft for Monday.
- **Sun 13, block 20.** No CI (minutes used up). Code review of every
  change since block 8's review (cfc79a8 to dfa2ddc, 11 commits), then the
  report draft. No bugs found.
  - Read again as a whole: the cut-off upload fix, the temporary file
    names, the two-step login tries, the alert error messages, the
    address checks, the reserved site ids, the shared pipe and the
    dependency updates. Each does what its log entry says. Alerts: a
    saved webhook address must parse before it is stored, so the one
    error that would print a whole address cannot happen.
  - New test: a ZIP of a folder made into that same folder leaves out
    its own half-written file. Block 9 checked this by hand; now a test
    keeps it (it fails when temporary files are not hidden).
  - Decision: the agent does not refuse the ids `skpimp` and `skppma`
    itself; the panel never hands them out (block 10). A refusal in the
    agent would make any existing site with such an id unmanageable, and
    a misuse could only remove that one site's own database logins.
  - `docs/testing/report.md` drafted for product managers: what was
    tested, the 53 faults fixed (each counted from this log), decisions,
    known limits and the owner's to-do list. Block 22 completes the
    release status.
  - Checks: make lint, go test -race ./..., web checks and shellcheck pass.
  - Minutes used: 0. Next: block 21 reads the report against the log
    once more and reruns "two actions at once" and the real-tool tests
    (Nginx, PHP-FPM, cron) on the final code.
- **Sun 13, block 21.** No CI (minutes used up). Last reruns on the
  final code (d3082fc). No bugs found.
  - Two actions at once: passed 10 times in a row under the race
    detector.
  - Real tools, here: Nginx accepts all 864 site setting combinations
    (this machine has no IPv6; CI servers check all 1,728), PHP-FPM all
    108 pools; the real cron, MariaDB and SSH tests pass.
  - Test fix: the real SSH test left the test site's key file in
    `/etc/ssh/skpanel_keys` (the product removes it when a site is
    deleted; the test deletes no site). The test now removes it
    afterwards. Checked: `/etc/ssh` and ufw match the backups, and no
    test database or login is left in MariaDB.
  - The report was read against the log again; its numbers hold.
  - Checks: make lint, go test -race ./..., web checks and shellcheck pass.
  - Minutes used: 0. Next: block 22 (Monday, final): finish the report's
    release status. Without a CI budget there is no full run and no
    1.0.0-beta.2 build (rule: release only from a full green run).
- **Mon 14, block 22 (final).** The full CI run for bd2581b was started
  (workflow_dispatch, run 49172863154); GitHub did not start any job:
  "recent account payments have failed or your spending limit needs to
  be increased". So, by the release rule, no 1.0.0-beta.2 build.
  - `docs/testing/report.md` finished: release status, what is needed to
    release (a small budget or 1 January), then full run, build and
    in-place upgrade with `install.sh`.
  - No code changed since block 21, so its checks (same code, bd2581b)
    stand. No further blocks are scheduled.
  - Minutes used: 0 (the refused run used none). Total this week: about
    655 minutes, all before 10 December.
- **Tue 15.** Owner: test again on 1 January when the free minutes reset,
  then discuss the next steps. Plan in `docs/testing/plan-january.md`;
  a reminder is scheduled for 1 January 2027, 11:00 IST.
- **Wed 16.** Owner made the repository public for the day (free minutes).
  Four full runs on real servers: run 1 (d08f980) upgrade test checked PHP
  too early; run 2 (98e03b6) HTTPS for unknown names showed another site,
  Nginx reload returned too early, rollback needed update keys; run 3
  (8691bff) two real tests shared a crontab, Nginx failed to start once on
  22.04 (no reason logged; the error now carries the service log); run 4
  (e19ad9e) all 11 jobs green. 1.0.0-beta.2 built from e19ad9e. Owner makes
  the repository private again. The January run is no longer needed.
