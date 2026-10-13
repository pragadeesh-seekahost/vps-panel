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

**Phase 0 — foundations.** What exists so far:

- the two-process architecture (unprivileged API plus root agent over a peer-authenticated Unix socket)
- a self-signed TLS panel
- a read-only overview (host facts, managed service status)
- systemd units, installer, release tarballs and CI

> [!WARNING]
> There is **no login yet**; claim, authentication and 2FA arrive in Phase 1. Do not install Phase 0 builds on customer servers.

## Layout

```
cmd/skpanel/          single binary: serve | agent | version
internal/agent/       root agent: socket server, peer-cred check, typed op registry, ops
internal/agentproto/  wire contract shared by agent and API
internal/agentclient/ API-side agent client
internal/api/         HTTP API, security middleware, embedded SPA handler
internal/config/      /etc/skpanel/config.toml
internal/sysinfo/     host facts from /proc
internal/tlsutil/     self-signed panel certificate
web/                  React + TypeScript + Vite UI, embedded via go:embed
packaging/            install.sh, systemd units, dev config
```

## Development

Requires Go 1.24+ and Node 22+.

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
