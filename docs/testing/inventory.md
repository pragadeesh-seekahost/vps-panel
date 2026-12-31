# What there is to test

Made in block 1 (9 December). The checklist the other areas work through.

## Size

| What | Count |
|---|---|
| API routes | 140 (5 public, 5 own-account before the gates, 130 behind them) |
| Agent operations | 84, with 48 request types that each have an allow-list check (`Validate`) |
| Web pages | 14 top-level pages; a website has 13 tabs (overview, app, WordPress, stats, disk usage, files, databases, redirects, cron, access, terminal, backups); backups 3 tabs; security 5 tabs |
| Commands | `serve`, `agent`, `claim-token`, `admin`, `update`, `db`, `support-bundle`, `doctor`, `firstboot`, `image-prep`, `uninstall`, `fs-worker`, `platform`, `version` |
| Ubuntu releases | 22.04, 24.04 |
| PHP versions | 8.1, 8.2, 8.3, 8.4 |
| Site kinds | static, PHP, WordPress (on PHP), Node.js app, Python app |
| Roles | owner, admin, site manager, viewer |

## Unit-test coverage per package (9 December)

Coverage of the Go unit tests alone. The real-server tests in CI run the
agent and commands for real; their coverage is not in these numbers.

| Package | % | | Package | % |
|---|---|---|---|---|
| cmd/skpanel | 3 | | internal/audit | 76 |
| internal/release | 20 | | internal/store | 76 |
| internal/agentproto | 42 | | internal/config | 77 |
| internal/doctor | 48 | | internal/fastcgi | 77 |
| internal/sites | 59 | | internal/backup | 78 |
| internal/agent | 59 | | internal/fsworker | 79 |
| internal/atomicfile | 63 | | internal/updater | 79 |
| internal/tlsutil | 64 | | internal/stats | 81 |
| internal/security | 64 | | internal/jobs | 82 |
| internal/secretbox | 66 | | internal/metrics | 84 |
| internal/alerts | 72 | | internal/usage | 87 |
| internal/sysinfo | 73 | | internal/stack | 88 |
| internal/api | 74 | | internal/platform | 89 |
| internal/auth | 74 | | internal/schedule | 95 |
| internal/support | 75 | | internal/cron | 96 |
| | | | internal/format | 100 |

## Gaps found

1. **Routes the real-server tests never call (18).** Own-account routes
   (log out, sessions, new recovery codes) and the live metrics stream are
   covered by unit tests. Not covered anywhere on a real server: folder ZIP
   download, WordPress removal, the support bundle, the security one-click
   fixes, alert channels (add, test, delete), the malware schedule and
   "recently changed files", log sources, the cron preview, a site's backup
   destinations, resetting another user's two-step login. → T8.
2. **Request checks without a test of their own (33 of 48).** Most call
   shared checks that are tested (slug, path, repository), but the wrapper
   itself is never given a bad request. → T3 fuzzes every operation through
   the agent's own dispatch.
3. **Combined coverage is unknown.** → T8 builds the real-server binary with
   coverage on, so the report can give one number for unit and real-server
   tests together.
4. **Permissions** were checked route by route for some roles only. → done
   in block 1 (T2), see the log.
