# Production checklist for every new feature

A feature is done only when every line below is checked. No exceptions for
"small" features.

## 1. Design

- [ ] Plain words in the UI. Every error says what happened and what to do.
- [ ] Decide who can use it (owner, admin, site manager, viewer) and which
      sites a site manager can reach.
- [ ] Add a line to `docs/threat-model.md` if it adds a new way in.

## 2. Security

- [ ] Root work goes through a typed agent operation with `Validate`. Never a
      free-form command.
- [ ] Every new API route is protected (`TestEveryRouteIsProtected` passes).
      A site manager gets 403/404 for another person's site.
- [ ] All input is checked on the server (names, paths, ports, sizes).
      Paths stay inside the site's folder.
- [ ] Secrets are encrypted at rest, never logged, and shown once.
- [ ] Every change is written to the activity log.
- [ ] Risky actions ask for confirmation or the password.

## 3. Safe changes and recovery

- [ ] Configuration is tested before it is used (for example `nginx -t`), and
      undone if the test fails.
- [ ] Long tasks run as jobs with live progress. Running one again is safe.
- [ ] If the panel or agent is killed half-way, a restart repairs it.
- [ ] It behaves with a full disk and low memory: a clear error, nothing
      left broken.
- [ ] Any data it stores is included in backups and restores.
- [ ] Removing it leaves nothing behind.

## 4. Tests

- [ ] Go unit tests, with the race detector, passing as a non-root user.
- [ ] An end-to-end step in `test/integration/run.sh` on real Ubuntu 22.04
      and 24.04.
- [ ] Upgrade test: a server on the previous release updates and keeps
      working.
- [ ] VM test (reboot, full disk, out of memory) if it adds or changes a
      service.
- [ ] UI checked on a desktop and a phone, with screenshots. No overflow, no
      half-loaded states.
- [ ] Shellcheck for any script it changes.

## 5. Docs and release

- [ ] A Help guide for the customer, plus `docs/architecture.md` and the
      README feature list.
- [ ] Full CI green on the exact commit that is released.
- [ ] Installed on the test VPS; `skpanel doctor` is clean; rollback to the
      previous version works.
