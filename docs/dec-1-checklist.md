# Checklist for when GitHub Actions minutes reset (1 December)

GitHub Actions stopped on 16 November: the free minutes for the month were
used up and the budget is $0, so CI jobs do not start. The repository stays
private. Everything below waits for the reset.

The last commit that passed full CI is `3c1cd95` (run #81, all jobs green).
Release 0.9.21 was built from it.

## 1. Before anything else

- [ ] Confirm Actions runs again: push a small change and check that the jobs
      get a machine (in #82 to #8x no job started at all).
- [ ] Keep the budget at $0. Only the free minutes are used.
- [ ] Make CI use fewer minutes, so the month's minutes last:
  - skip CI for changes that only touch documents (`docs/`, `*.md`);
  - run the heavy jobs (integration, upgrade, vm) when Go code, packaging or
    tests change, or when started by hand, not for UI-only changes.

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

- [ ] Every job green: web, go, integration (22.04 and 24.04), upgrade, vm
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

- [ ] Websites managed by different people: one site's app must not be able
      to take over or reach another site's app port (systemd `SocketBind`
      rules for the site user slices; site terminals run inside the site's
      slice).
- [ ] Stopping a core service: a clearer warning ("All your websites will go
      offline") and a "Stopped by you" label, so a stop is not mistaken for
      a crash.
- [ ] `skpanel doctor`: explain in plain words when there is no update root
      (the update timer is off on purpose).
- [ ] Finish the review: inputs and secrets, terminals and apps.
- [ ] Full CI green, then release.

## 5. Step 7: release and the VPS

- [ ] Release the version with Step 6 (only from a commit with full CI green).
- [ ] Install it on the VPS with the usual upgrade steps.
- [ ] Run the remaining Node.js app tests on the VPS with a real domain.

## 6. Feature asked for: malware scan at upload time

Today malware is found by the nightly scan (2 AM by default) or "Scan now",
not when a file is uploaded.

- [ ] Files uploaded through the panel's file manager are scanned as they
      arrive; an infected file is refused or quarantined, and the person
      uploading sees why.
- [ ] Optional, off by default (uses about 1 GB more memory): ClamAV
      on-access scanning (`clamonacc`) of the site folders, so files that
      arrive over SFTP or through WordPress are checked too.
- [ ] Findings show on Security → Malware and raise an alert.

## 7. Feature asked for: PostgreSQL for websites

Today websites can use only MariaDB (MySQL-compatible). cPanel offers MySQL
or MariaDB and PostgreSQL, so customers will expect PostgreSQL too.

- [ ] Install PostgreSQL in one click next to MariaDB (Ubuntu's own
      package), listening on localhost only.
- [ ] Per site: create databases and users with generated passwords,
      import and export, each site limited to its own databases.
- [ ] Included in backups and restores, the security score, the Services
      card and the integration tests.

## Later

- Debian 12, then AlmaLinux and Rocky 9.
