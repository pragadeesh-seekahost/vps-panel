# skpanel — VPS control panel

A free, self-hosted control panel that ships pre-installed on every SeekaHost VPS. The customer opens `https://<server-ip>:8443`, claims the server, and manages it from the browser:

- monitoring
- websites and one-click WordPress
- files, databases and cron
- SSH/SFTP keys
- SSL, firewall and backups

The panel runs entirely on the customer's server. It needs no SeekaHost, Virtualizor or WHMCS connection; the only central service is a static update server for signed releases.

- **Plan and roadmap:** [docs/PLAN.md](docs/PLAN.md)
- **How it fits together:** [docs/architecture.md](docs/architecture.md)
- **Security model:** [docs/threat-model.md](docs/threat-model.md)

## Status

**Phase 1a is done.** What exists so far:

- **Two-process architecture:** an unprivileged API plus a root agent over a peer-authenticated Unix socket.
- **Claim flow:** a one-time claim code is shown in the SSH login message and by `sudo skpanel claim-token`.
- **Owner account:** argon2id password and mandatory two-step login (TOTP) with 10 single-use recovery codes.
- **Sessions:** server-side, `__Host-` SameSite=Strict cookies, CSRF token and Origin checks, 30 min idle / 12 h absolute timeouts, a list of signed-in devices with sign-out.
- **Brute-force protection:** per-IP rate limits, account lockout with backoff, and a Fail2ban-ready `auth.log`.
- **Tamper-evident activity log:** hash-chained, with a verify button.
- **Recovery commands** for the root shell: `skpanel admin reset-password` and `skpanel admin disable-2fa`.
- **Overview page** with service start/stop/restart (owner and admin only, audited).

Next is Phase 1b: signed automatic updates with rollback, first boot and the OS image.

## Layout

```
cmd/skpanel/          single binary: serve | agent | claim-token | admin | version
internal/auth/        passwords, TOTP, recovery codes, claim, login, sessions, rate limits
internal/audit/       hash-chained activity log
internal/store/       SQLite state database and migrations
internal/secretbox/   encryption of secrets at rest
internal/agent/       root agent: socket server, peer-cred check, typed op registry, ops
internal/agentproto/  wire contract shared by agent and API
internal/agentclient/ API-side agent client
internal/api/         HTTP API, security middleware, embedded SPA handler
internal/config/      /etc/skpanel/config.toml
internal/sysinfo/     host facts from /proc
internal/tlsutil/     self-signed panel certificate
web/                  React + TypeScript + Vite UI, embedded via go:embed
packaging/            install.sh, systemd units, SSH login message, dev config
```

## Development

Requires Go 1.26+ (the toolchain pinned in go.mod is fetched automatically) and Node 22+.

```sh
make web          # build the UI into web/dist (embedded into the binary)
make check        # gofmt, vet, staticcheck, tests (-race), govulncheck
make build        # bin/skpanel
```

To run locally without root, use three terminals:

```sh
make dev-agent            # agent on /tmp/skpanel-dev/agent.sock, admits your own uid
make dev-serve            # API on https://127.0.0.1:8443
cd web && npm run dev     # optional: Vite dev server with hot reload, proxies /api
```

## Installing a test build

Use an Ubuntu 22.04 or 24.04 test VPS:

```sh
make dist VERSION=0.1.0-dev
scp dist/skpanel_0.1.0-dev_linux_amd64.tar.gz root@test-vps:
ssh root@test-vps 'tar xzf skpanel_*.tar.gz && cd skpanel_*/ && ./install.sh'
```

The installer:

- creates the `skpanel` system user
- sets up `/opt/skpanel/releases/<version>` with an atomic `current` symlink
- installs `/etc/skpanel`, `/var/lib/skpanel` and `/var/log/skpanel`
- enables both systemd units and opens 8443/tcp in UFW if UFW is active
- waits for `/healthz`, then prints the URL and the certificate fingerprint

Updates will come from the signed TUF repository rather than apt. The updater owns `/opt/skpanel`, so the panel is shipped as a tarball, not a `.deb`.
