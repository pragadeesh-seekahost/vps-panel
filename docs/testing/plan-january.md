# January plan: full run and 1.0.0-beta.2

Agreed with the owner on 15 December: test again once GitHub's free minutes
reset on 1 January, then stop and discuss the next steps together. The rules
in `plan.md` ("Decisions while the owner is away") still apply.

Starts: Friday 1 January 2027, 11:00 IST (a reminder is scheduled in the
Claude session).

## Steps

1. **Check the minutes are back.** Pull the branch
   `claude/nifty-albattani-9ndggj` and start the full CI run (Actions,
   "Run workflow"). If GitHub still refuses ("spending limit"), stop and
   tell the owner; nothing else runs.
2. **Local checks first, while the run starts:** make lint,
   go test -race ./..., web typecheck, lint, format and build,
   shellcheck, npm audit.
3. **Full run on real servers** (all jobs, Ubuntu 22.04 and 24.04, about
   80 minutes). It covers what has not run on real servers since
   9 December: the fixes from blocks 7 to 21 (uploads, two-step login,
   alerts, Fail2ban, zip and staging errors, upgrade from beta.1, rollback).
4. **If a job fails:** find the cause, write a test that fails, fix it
   cleanly, run the checks, run again. Budget: at most 4 full runs (about
   320 of the 2,000 free minutes); log the minutes used in `plan.md`.
5. **If every job passes:** build from that exact commit with
   `make dist VERSION=1.0.0-beta.2`, check the tarball starts
   (`skpanel version`), and send the amd64 tarball to the owner with
   short in-place upgrade steps (`install.sh`, no reinstall; sites and data
   stay).
6. **Write it up:** add the result to `report.md` (release status) and a
   log entry to `plan.md`. Then stop.

## To discuss with the owner afterwards

- Hands-on checks on the test server together: a real domain with a real
  Let's Encrypt certificate, one real site of each kind (PHP or WordPress,
  Node.js, Python) opened from the internet, a backup and restore, a
  malware scan, `skpanel doctor`.
- Whether to test more app types (Django, FastAPI, Next.js) and real
  visitor load before 1.0.
- When beta.2 becomes 1.0.
- The feature idea: an alert when a certificate fails to renew.
- The owner's to-do list: new Virtualizor and VNC passwords, root SSH
  key-only (after checking key sign-in works), a safe copy of `id_ed25519`.
