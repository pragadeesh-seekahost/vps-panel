# Checklist for when GitHub Actions minutes reset (1 December)

GitHub Actions stopped on 16 November: the free minutes for the month were
used up and the budget is $0, so CI jobs do not start. The repository stays
private. Everything below waits for the reset.

The last commit that passed full CI is `482cdd7` (run #130, 3 December, all
11 jobs green). Release 0.9.32 (disk usage) was built from it.
Before that: `31bd464` (run #126), release 0.9.31 (visitor stats).
Before that: `94654ee` (run #124), release 0.9.30 (redirects).
Before that: `0e8cf45` (run #117), release 0.9.29 (staging copies).
Before that: `359d278` (run #113), release 0.9.28 (UI fixes and PostgreSQL).
Before that: `1ae3a06` (run #107), release 0.9.27 (malware checks on arrival).
Before that: `9e14325` (run #103), release 0.9.26; `1925ffa` (run #99),
release 0.9.25. Before that: `3c1cd95`
(run #81), release 0.9.21.

Every new feature below follows `docs/feature-checklist.md` (the production
checklist) before it counts as done. `docs/cpanel-comparison.md` lists the
cPanel features that are planned or not decided yet.

## 1. Before anything else

### The minute budget

The free plan gives 2,000 minutes a month for a private repository. Run #81
(the last full run) billed about 54 minutes:

| Job | Minutes |
|---|---|
| integration (22.04 + 24.04) | 12 + 14 |
| vm (jammy + noble) | 7 + 6 |
| go | 6 |
| upgrade (22.04 + 24.04) | 3 + 3 |
| web, shell, image-template | 1 + 1 + 1 |

That is about 37 full runs a month. November ran out on the 12th: every
push, documents included, ran everything, and fixing a red run took several
pushes.

### The day plan

1. [x] Make the minute-saving CI change (the owner said yes on 30 November).
       Pushing it changes the workflow, so that push runs every job: it is
       also the full run of step 3.
   - a push that changes only documents runs nothing;
   - a UI-only push runs web, go, shell and image-template (about 9 minutes);
   - the real-server jobs (integration, upgrade) run when anything else
     changes;
   - the VM job runs only when packaging, the VM test or the workflow changes;
   - "Run workflow" (manual) runs everything; a release is built only from a
     commit whose full run is green.

   Until it is in, every push (documents too) costs a full run of about
   54 minutes.
2. [x] Confirm Actions runs again: the first run's jobs get a machine (in #82
       to #94 no job started at all).
3. [x] One full run on the newest commit (run #99 on `1925ffa`, 1 December:
       all 11 jobs green). It tests every commit in section 2
       together, so there is no need to run them one by one.
4. [x] Green: build 0.9.25 from that exact commit. It is the first SeekaDock
       version that passed full CI. The owner installs it on the VPS and does
       the checks in section 3.
5. [ ] Red: find the cause, fix it, test locally first, push once, and run
       again. No skipped or disabled tests.
6. [ ] No new work starts until steps 1 to 5 and the hand checks in
       section 3 are all done (the owner's rule, 30 November).
7. [ ] Then Step 6 (section 4), one item at a time, each passing
       `docs/feature-checklist.md`. Push once an item is finished, not after
       every small edit.
- [ ] Keep the budget at $0. Only the free minutes are used.

## 2. Full CI on the commits that never ran it

These commits were made while Actions was stopped. A full run on the latest
commit tests all of them together:

| Commit | What changed | What tests it |
|---|---|---|
| `92db88e` | Production plan: Phase 5 results (document only) | nothing to test |
| `8590ff6` | Agent unit without OOMScoreAdjust; a test that every API route is protected | `go` job (route test), `vm` job (memory test: the out-of-memory killer must still spare the panel and the agent) |
| `f45d51c` | SeekaDock: new light design on every page; two-step login names "SeekaDock" | `web` job (build) |
| `3090754` | Security page: new score card and protection tiles | `web` job (build) |
| `7740557` | DM Sans font again; chart and Needs attention the same height; back button on the title line | `web` job (build) |
| `1171bdb` | The SeekaDock name in the logo is a drawing, not selectable text | `web` job (build) |

- [x] Every job green (run #99): web, go, integration (22.04 and 24.04), upgrade, vm
      (jammy and noble), shell, image-template.
- [ ] If a job fails, fix the cause (no skipped or disabled tests) and run
      again.

Releases 0.9.22 (`3090754`), 0.9.23 (`7740557`) and 0.9.24 (`1171bdb`) were built before CI could run, at the owner's
request. Local checks passed (web build, lint, Go tests with the race
detector, shellcheck). The dependency scan (`make vuln`) could not run here
(network). If the full run finds a problem, the fix goes into the next release.

## 3. Checks by hand on the VPS (CI does not cover these)

- [ ] Every page opens and looks right after the 0.9.24 update (compare with
      the screenshots from 16 November); the chart fills its card and Needs attention scrolls inside it.
- [ ] The page-open animation and the bottom search bar (full on open, short
      after scrolling, opens on hover).
- [ ] Phone view of Overview and Backups.
- [ ] Two-step login: codes from the authenticator app added before the
      update still work; a new setup shows "SeekaDock".

## 4. Step 6: the rest of the security review

Done so far: agent memory priority (`8590ff6`); every API route checked for
sign-in and role (`8590ff6`).

Still to do:

- [x] Websites managed by different people: one site's app must not be able
      to take over or reach another site's app port. Done with an nftables
      guard keyed on the sending user (covers apps, PHP, cron, SSH and
      terminals alike, which per-unit `SocketBind` rules could not), loaded
      at boot and by the agent; tested on real servers and after a reboot.
- [x] Stopping a core service: a dialog that says what goes down with it
      (per service) and a "Stopped by you" / "Stopped by <person>" label
      from the activity log, so a stop is not mistaken for a crash.
- [x] `skpanel doctor`: explains in plain words when there is no update
      root (the update timer is off on purpose) and no longer suggests
      starting the timer.
- [x] Finish the review: inputs and secrets, terminals and apps. Request
      size limits, strict JSON, security headers, file modes and log lines
      checked; the secret key's permissions are now tightened at start if
      they were widened. Terminals and apps were reviewed in `8590ff6`.
- [x] Full CI green (run #103 on `9e14325`, 1 December, all 11 jobs), then
      release: 0.9.26 built from it.

## 5. Step 7: release and the VPS

- [x] Release the version with Step 6 (only from a commit with full CI green):
      0.9.26.
- [x] Install it on the VPS with the usual upgrade steps (owner, 1 December:
      "all good").
- [ ] Run the remaining Node.js app tests on the VPS with a real domain.
      On hold at the owner's request (1 December): it is testing done by the
      owner, no code. CI already runs Node.js and Python apps end to end on
      Ubuntu 22.04 and 24.04; what only this test adds is a real domain, real
      DNS and a real Let's Encrypt certificate.

## 6. Features chosen by the owner (30 November)

Built after the testing (sections 1 to 3) and Step 6, one at a time, in this
order. Each one passes `docs/feature-checklist.md` before the next starts.

### 6.1 Malware scan at upload time (done: 0.9.27, run #107)

Today malware is found by the nightly scan (2 AM by default) or "Scan now",
not when a file is uploaded.

- [x] Files uploaded through the panel's file manager are scanned as they
      arrive (the panel's web-malware signatures, about 0.2 s); an infected
      file goes straight to quarantine and the upload says "Upload blocked:
      ... contains malware". Shown as "Blocked at upload" on Security >
      Malware, with an alert and an activity-log entry.
- [x] Files that arrive any other way (SFTP, WordPress, apps, cron) are
      caught too: the owner chose (1 December) a lightweight watcher in the
      agent instead of ClamAV's on-access daemon (which keeps about 1 GB in
      memory). It follows every site with inotify, checks new and changed
      files every 2 seconds with the same fast signatures, quarantines a
      match at once; the panel records it within about 15 seconds ("Caught
      on arrival"). On by default; restored or ignored files are not caught
      again unless they change.
- [x] Findings show on Security → Malware and raise an alert.

### 6.2 PostgreSQL for websites (done: 0.9.28, run #113)

Today websites can use only MariaDB (MySQL-compatible). cPanel offers MySQL
or MariaDB and PostgreSQL, so customers will expect PostgreSQL too.

- [x] Install PostgreSQL in one click next to MariaDB (Ubuntu's own
      package: 14 on 22.04, 16 on 24.04), listening on localhost only.
- [x] Per site: create databases and users with generated passwords,
      import and export, each site limited to its own databases (each
      database has an owner role; its users join it and share its tables;
      CONNECT is closed to everyone else, the shared postgres database too).
- [x] Included in backups and restores, the security score, the Services
      card, automatic restart, the server repair and the integration tests.

### 6.3 Staging copy of a site (done: 0.9.29, run #117)

- [x] Copy a PHP or static site (files, MariaDB and PostgreSQL databases)
      to a staging address, `staging.example.com` by default, as a site of
      its own: own system user, PHP pool and databases (`<copy>_<name>`).
      Files are read as the live site's user and written as the copy's, so
      neither can reach the other's files. Owners and admins only.
- [x] Push the copy back to live (files, databases or both), always after
      an automatic safety backup of the live site (the push stops if it
      fails). The live site keeps its own `wp-config.php`; each database
      replaces the live one of the same name, whose users keep access.
- [x] WordPress: database name, user and password set in the copy; the
      address changed to the copy's and back on push; search setting
      restored.
- [x] Hidden from search engines: `X-Robots-Tag: noindex`, a closed
      `robots.txt` and WordPress's own setting.
- [x] A live site with a staging copy cannot be deleted; deleting the copy
      removes its databases. Help article "Try changes on a staging copy".
- [x] Tests: agent unit test (copy, kept files, swap), panel unit tests
      (create, push order, safety backup failure, files only), integration
      step "staging" on Ubuntu 22.04 and 24.04.
- [x] Full CI green (run #117 on `0e8cf45`, all 11 jobs), release 0.9.29.

### 6.4 Redirects (done: 0.9.30, run #124)

- [x] Per site (Redirects tab): an exact path, matched with or without a
      trailing slash, to a path of the site or a full http(s) address; 301
      or 302; the visitor's query kept unless the target has its own; a
      list to add, edit and remove (up to 500). Anyone who may change the
      site's settings.
- [x] Written into the site's Nginx config as exact-match locations,
      checked with `nginx -t`; if rejected the server keeps its config and
      the panel its previous list. Input that could change the config
      (quotes, `$` variables, braces in a target, control characters) and
      `/.well-known/` are refused, in the panel and again by the agent.
- [x] Tests: validation and rendering (with a real `nginx -t`), the panel
      service (saved, kept by later changes, refused input, rollback), and
      integration step "redirects" on Ubuntu 22.04 and 24.04. Help article
      "Redirect an old address to a new one".
- [x] Full CI green (run #124 on `94654ee`, all 11 jobs), release 0.9.30.
      The upgrade test now also accepts a new table if it starts empty.

### 6.5 Visitor stats per site (done: 0.9.31, run #126)

- [x] Visitors (once a day), page views, requests, data sent, bots apart,
      answers by status class, top pages, referrers (other sites only),
      countries (free DB-IP Lite database, CC BY 4.0, downloaded monthly;
      the rest works without it) and missing pages (404), read from the
      site's own Nginx log by the agent every 5 minutes and when the Stats
      tab is opened. Anyone who can see the site.
- [x] Today (by hour), 7 days, 30 days (by day) and 12 months (by month);
      daily totals kept 13 months; no tracking code in the customer's
      pages; no visitor address stored (day-keyed hashes, deleted after a
      day). Rotation, truncation and half-written lines handled.
- [x] Tests: the log reader (rotation, truncation, parts, links refused,
      bots, pages, referrers, countries with a test database, the database
      download refusing damaged or wrong files), the panel service through
      the real reader (no double counting, hours adding up, caps,
      clean-up, removed with the site), API roles, integration step
      "stats" on Ubuntu 22.04 and 24.04. Help article "See how many people
      visit a website". Screenshots on desktop and phone.
- [x] Full CI green (run #126 on `31bd464`, all 11 jobs), release 0.9.31.

### 6.6 Disk usage per site (done: 0.9.32, run #130)

- [x] Size of each site's files (on disk, hard links once, links not
      followed, walked as the site's own user), its MariaDB and PostgreSQL
      databases, its backups (on this server and elsewhere) and the total
      on this server, shown on the Websites list and a "Disk usage" tab.
- [x] Measured every 6 hours and on "Measure now" (a job), kept as one
      point a day for 13 months, with the 10 largest folders and files. A
      stopped database server keeps its last known size and is reported.
- [x] "Website growing fast" notice (1 GB and half its size in a day, once
      a day); the disk nearly full is the existing server alert.
- [x] Tests: the walk (hard links, links, folders picked), the service
      (summary, history, problems, failed walk saves nothing, alert once a
      day, removed with the site, the job), backup sizes per site, API
      roles, integration step "usage" on Ubuntu 22.04 and 24.04. Help
      article "See how much space a website takes". Screenshots on desktop
      and phone.
- [x] Full CI green (run #130 on `482cdd7`, all 11 jobs), release 0.9.32.
      Run #128 found that Ubuntu images ship PostgreSQL installed but
      stopped: a stopped server the site never used is now skipped.

### 6.7 Password-protected folders (postponed by the owner, 4 December)

Moved to section 8: user permissions cover the panel, not website
visitors, but no customer needs this yet.

## 7. Before customers get it (Phase R in docs/PLAN.md)

- [ ] Update server: pick the static host and CDN for
      `updates.seekahost.com`, hold the signing-key ceremony
      (`docs/runbooks/update-server.md`), and run the daily `refresh` job
      with an alert. Until then automatic updates cannot run ("no update
      root" in `skpanel doctor`). Done in code: the release tool renews
      every signature before it expires and the root keys once a year,
      and can replace a leaked online key; the whole runbook is rehearsed
      in CI on test servers (`test/release/rehearsal.sh`).
- [ ] Test fleet: 2 or 3 spare VPSes (Ubuntu 22.04 and 24.04) that run the
      integration test nightly and follow `beta`.
- [ ] Virtualizor OS template: import the Packer image (`image/README.md`)
      with cloud-init. CI already builds it for 22.04, 24.04 and 26.04 and
      checks two servers from one image get different claim codes,
      certificates, machine ids and host keys.
- [ ] Internal trial: 5 to 10 SeekaHost servers on `beta` for two weeks,
      with `docs/runbooks/test-on-vps.md`.
- [ ] Existing customers: a help article for the one-line install command
      (built: it checks the signed tarball before running anything).

## 8. Features postponed for later

- [ ] Password-protected folders: per site, pick a folder, add users with
      passwords (stored hashed); Nginx asks for the password before the
      folder opens, and PHP inside it still works.
- [ ] Restore a backup into a different site; restore the panel's own
      settings from the screen.
- [ ] More one-click apps: Laravel, Joomla, Drupal, Ghost.
- [ ] Ask for the password again before every risky action (a general
      10-minute "sudo" window; today only some actions ask).

## 9. Not in version 1 (maybe later)

- Email hosting, DNS hosting, managing several servers from one panel,
  reseller packages, a Docker app catalogue.

## 10. Later

- [ ] Debian 12, then AlmaLinux and Rocky 9.

## For the owner

- [ ] Change the root, Virtualizor and VNC passwords that were shared in
      chat; set root SSH to keys only; keep a backup of the SSH key.
