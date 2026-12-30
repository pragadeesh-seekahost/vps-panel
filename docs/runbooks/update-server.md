# Running the update server

The update server is a directory of static files: TUF metadata plus signed
release tarballs. Any HTTPS static host works, for example object storage
with a CDN in front. Panels only ever download from it. It holds no
customer data, and no secret ever touches it.

Default URL in panels: `https://updates.seekahost.com/skpanel/` (set in
`/etc/skpanel/config.toml` under `[update]`). Change the default in
`internal/config/config.go` and `packaging/install.sh` before the first
release if the hostname differs.

## Keys and who holds them

| Key | Signs | Lives | Expiry of what it signs |
|---|---|---|---|
| `root.key` | which keys may sign each role | **Offline**: hardware token or an air-gapped machine, held by 2 named people | 1 year |
| `targets.key` | what can be installed (releases, channel manifests) | Release pipeline secret | 90 days |
| `snapshot.key` | a consistent view of `targets` | Release pipeline secret | 30 days |
| `timestamp.key` | freshness | Daily job secret | 3 days |

If the timestamp is not re-signed for 3 days, panels stop accepting
metadata. They keep running, but they won't update. This expiry is what
stops an attacker from freezing servers on an old release.

## One-time setup (key ceremony)

On the offline machine:

```sh
make release-tool
bin/skpanel-release init --repo update-repo --keys keys
```

Then:

1. Store `keys/root.key` offline, with a sealed backup.
2. Move `targets.key`, `snapshot.key` and `timestamp.key` into the pipeline's secret store.
3. Commit `update-repo/metadata/1.root.json` to the release process. Every build bundles it with `make dist UPDATE_ROOT=...`, and installs pin it as `/etc/skpanel/update/root.json`.

## Publishing a release

```sh
make dist VERSION=1.2.0 UPDATE_ROOT=update-repo/metadata/1.root.json
bin/skpanel-release publish --repo update-repo --keys keys --channel beta --version 1.2.0 \
  --artifact amd64=dist/skpanel_1.2.0_linux_amd64.tar.gz \
  --artifact arm64=dist/skpanel_1.2.0_linux_arm64.tar.gz
# upload update-repo/metadata, update-repo/targets and, for stable, update-repo/install.sh
```

Publishing to `stable` also writes `install.sh`, the script behind the
one-line install command:

```sh
curl -fsSL https://updates.seekahost.com/skpanel/install.sh | sudo bash
```

It names that release's tarballs and their SHA-256, so upload it after the
targets, and serve it with a short cache time (5 minutes or less) so new
servers get the new release soon after it is published. `--url` sets the
address it downloads from, when the repository is served elsewhere.

Promote to stable by publishing the same tarballs with `--channel stable`.

## Emergency: withdraw a bad release

```sh
bin/skpanel-release publish --repo update-repo --keys keys --channel stable --version 1.2.1 \
  --artifact amd64=dist/skpanel_1.2.1_linux_amd64.tar.gz --revoke 1.2.0
```

Servers running a withdrawn version install the replacement on their next
hourly check. That happens even when automatic updates are off. Use
`--min-version` to force everyone below a version up.

## Daily job

```sh
bin/skpanel-release timestamp --repo update-repo --keys keys   # then upload metadata/timestamp.json
```

Alert if it has not run in 24 hours.

## Rotating a compromised online key

1. Bring the root key out.
2. Generate a replacement key and add it to a new `N.root.json` (version + 1) in place of the old one.
3. Sign the new root with the old and new root keys.
4. Publish it.

Panels follow root rotations automatically. Tooling for this step is still
to be added to `skpanel-release` (tracked in PLAN.md).
