# Architecture

See [PLAN.md](PLAN.md) §2 for the full target design. This page describes what is built and the rules new code follows.

## Processes

| Process | User | Listens on | Job |
|---|---|---|---|
| `skpanel serve` | `skpanel` | `:8443` (TLS) | HTTP API, embedded UI, auth (Phase 1), jobs, metrics |
| `skpanel agent` | root | `/run/skpanel/agent.sock` | The only code that changes the system |
| `skpanel update` (Phase 1) | root | — | TUF client, stage, switch, health gate, rollback |

`skpanel serve` refuses to start as root. The agent refuses to start as non-root unless `--dev` is passed.

## Agent protocol

Defined in `internal/agentproto`:

- One JSON `Request{op, params}` per connection, answered by one `Response{ok, result | error}`.
- Messages are capped at 1 MiB.

Every connection passes two checks before any byte is parsed:

1. **Filesystem permission.** The socket is `root:skpanel 0660`.
2. **Kernel-verified peer uid** (`SO_PEERCRED`). Only uid 0 and the panel user's uid are accepted.

### Adding an operation

1. Add the op name and its param/result types to `internal/agentproto`.
2. In `internal/agent`, give the params type a `Validate()` method. It is an allow-list: reject anything not explicitly permitted (unit names, domains, usernames, paths, ports).
3. Register the op with `agent.Typed(fn)`. This rejects unknown JSON fields and calls `Validate()` before `fn` runs.
4. Run external commands with `exec.CommandContext(ctx, bin, args...)`, putting `--` before user-derived arguments. **Never use `sh -c`.**
5. Return an `*agentproto.Error` for failures the user should see. Any other error is logged and reported as a generic `internal` error.
6. Add tests next to `server_test.go`. Cover the happy path, every validation rejection, and a check that a rejected request never reaches the system (fakes record calls).

## HTTP API

- **Routes** live in `internal/api`. JSON errors use the shape `{"error":{"code","message"}}`.
- **Every response gets:**
  - strict CSP (`script-src 'self'`, no inline script)
  - `X-Frame-Options: DENY`
  - `nosniff`
  - `Referrer-Policy: no-referrer`
  - COOP/CORP
- **Every request:**
  - has its body capped at 1 MiB
  - is logged as structured JSON (method, path, status, duration, request id)
- `/api/v1/*` responses are `Cache-Control: no-store`.
- `/healthz` returns 200 only when the agent answers a ping. The updater uses it as its health gate.
- The SPA falls back to `index.html` for client routes. Fingerprinted `assets/*` are served as immutable.

## On-disk layout

| Path | Owner / mode | Contents |
|---|---|---|
| `/opt/skpanel/releases/<v>/skpanel` | root 0755 | Immutable releases (newest 3 kept) |
| `/opt/skpanel/current` | symlink | Switched atomically (`ln -sfn` + `mv -T`) |
| `/etc/skpanel/config.toml` | root:skpanel 0640 | Config |
| `/etc/skpanel/tls/` | skpanel 0700 | Panel cert/key (key 0600) |
| `/var/lib/skpanel/` | skpanel 0750 | State (SQLite from Phase 1) |
| `/var/log/skpanel/` | skpanel 0750 | Logs (audit/auth from Phase 1) |
