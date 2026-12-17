# Plan: the Nginx failure on Ubuntu 22.04, and every app type

Agreed with the owner on 16 December, after 1.0.0-beta.2. The rules in
`plan.md` still apply: a test that fails first, a clean fix at the cause,
no test skipped or weakened, release only from a full green run.

Full runs on GitHub need the repository public for the test days (free) or
a small spending budget (about $1 a run).

## Part A: why Nginx did not start once on Ubuntu 22.04 (about 1 day)

Seen once (run 3, commit 8691bff, web stack install), never again. The
log of that moment was not kept; the panel and the test now keep it.

1. **Read the install path step by step** on 22.04: what apt does when
   Nginx is already installed or new, when Nginx starts, and when the
   panel reloads it. Look for two things happening at once.
2. **Make it happen on purpose:** run the 22.04 install 10 times in a row
   on GitHub (a workflow option that runs only that job), with Nginx's
   own log and the open ports saved each time.
3. **Fix at the cause**, with a test that fails before the fix. If it
   turns out to be the GitHub machine and not the panel, write down the
   proof.

## Part B: every kind of website the panel can run (about 3 days)

**Done 17 December:** passes on Ubuntu 22.04 and 24.04 (CI job
`frameworks`, `test/integration/frameworks.sh`). Results and the owner's
decisions are in `report.md`, "Every kind of app". Crash restarts, memory
limit, stop/start, reboot and terminal are covered for apps by the main
integration test. Staging copies are for PHP and static sites only (by
design), so the Laravel site's copy is tested.

Each app is tested on Ubuntu 22.04 and 24.04, from a fresh site to deletion:
create the site, upload the code, install packages from the panel, start,
open over HTTP and HTTPS, crash and restart by itself, logs, memory limit,
stop and start, server reboot, backup and restore, staging copy, terminal,
change of Node.js or Python version, delete.

| Kind | Apps | What is special |
|---|---|---|
| Node.js | Express, Next.js, Nuxt, NestJS | Next.js and Nuxt need a build step (`npm run build`) before start |
| Python | Django, FastAPI, Flask (done) | Django: database migrations, static files, admin sign-in; FastAPI: uvicorn, WebSockets |
| PHP | Laravel, plain PHP and WordPress (done) | Laravel: the `public/` folder, `artisan`, its scheduler in cron, queues |
| Databases | each app above with MariaDB, and with PostgreSQL where the app supports it | connection settings, backup and restore of the data |

Expected gaps (to confirm by testing): the panel installs packages but
has no build step; Django needs `migrate` and `collectstatic`; Laravel
needs `public/` as the web folder. Each gap found is shown to the owner
with a proposal before anything is added to the panel.

## Part C: with the owner, on the real test server (about 1 hour)

Upgrade to beta.2 in place, then: a real domain with a real Let's
Encrypt certificate, one site of each kind opened from the internet,
a backup and restore, a malware scan, `skpanel doctor`.

## Then

A final full run on GitHub; if every job passes, 1.0.0-beta.3 (or 1.0 if
the owner agrees) is built from that commit.
