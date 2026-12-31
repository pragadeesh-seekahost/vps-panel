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
| `timestamp.key` | freshness | Release pipeline secret | 3 days |

Panels refuse signed files past their expiry. They keep running, but they
won't update. The short timestamp expiry is what stops an attacker from
freezing servers on an old release. The daily job (below) renews every
signature before it expires, so a quiet stretch without releases is safe;
the root keys are renewed once a year by hand.

## One-time setup (key ceremony)

On the offline machine:

```sh
make release-tool
bin/skpanel-release init --repo update-repo --keys keys
```

Then:

1. Store `keys/root.key` offline, with a sealed backup.
2. Move `targets.key`, `snapshot.key` and `timestamp.key` into the pipeline's secret store. The release pipeline and the daily job both use them.
3. Commit `update-repo/metadata/1.root.json` to the release process. Every build bundles it with `make dist UPDATE_ROOT=...`, and installs pin it as `/etc/skpanel/update/root.json`.

## Publishing a release

```sh
make dist VERSION=1.2.0 UPDATE_ROOT=update-repo/metadata/1.root.json
bin/skpanel-release publish --repo update-repo --keys keys --channel beta --version 1.2.0 \
  --artifact amd64=dist/skpanel_1.2.0_linux_amd64.tar.gz \
  --artifact arm64=dist/skpanel_1.2.0_linux_arm64.tar.gz
```

Upload in this order, so a server never sees a signed file that points at
something not there yet:

1. `update-repo/targets/`
2. the numbered files in `update-repo/metadata/` (`N.root.json`, `N.targets.json`, `N.snapshot.json`)
3. `update-repo/metadata/timestamp.json`
4. for stable, `update-repo/install.sh`, then `update-repo/latest.json`

Publishing to `stable` also writes `install.sh`, the script behind the
one-line install command:

```sh
curl -fsSL https://updates.seekahost.com/skpanel/install.sh | sudo bash
```

It names that release's tarballs and their SHA-256, so upload it after the
targets, and serve it with a short cache time (5 minutes or less) so new
servers get the new release soon after it is published. `--url` sets the
address it downloads from, when the repository is served elsewhere.

Publishing to `stable` also writes `latest.json`, which the website's
download page reads: the version, release date, release notes link
(`--notes-url`), the install command, and each tarball's download address,
SHA-256 and size. Serve it with the same short cache as `install.sh`, and
with `Access-Control-Allow-Origin: https://seekahost.com` (the website's
address) if the page reads it from the visitor's browser.

Promote to stable by publishing the same tarballs with `--channel stable`.

## Emergency: withdraw a bad release

Publish the replacement to every channel that has the bad release: a
server reads only its own channel's list.

```sh
for channel in beta stable; do
  bin/skpanel-release publish --repo update-repo --keys keys --channel $channel --version 1.2.1 \
    --artifact amd64=dist/skpanel_1.2.1_linux_amd64.tar.gz \
    --artifact arm64=dist/skpanel_1.2.1_linux_arm64.tar.gz --revoke 1.2.0
done
```

Servers running a withdrawn version install the replacement on their next
hourly check. That happens even when automatic updates are off. Use
`--min-version` to force everyone below a version up.

## Daily job

```sh
bin/skpanel-release refresh --repo update-repo --keys keys   # then upload metadata, as above
```

It signs the timestamp, and the targets and snapshot when they are within
30 and 7 days of expiring. Alert if it has not succeeded in 24 hours. From
30 days before the root keys expire it fails, saying so, until they are
renewed: that alert is the reminder for the yearly renewal.

## Yearly: renew the root keys

On the offline machine, with a copy of `update-repo/metadata`:

```sh
bin/skpanel-release renew-root --repo update-repo --keys offline-keys
```

It writes the next `N.root.json`, valid for another year. Upload it with
the metadata. Panels pick it up on their next check, including servers
installed from an older image or tarball.

## Replacing a leaked online key

Do this with the yearly renewal, at once if a key may have leaked:

```sh
bin/skpanel-release renew-root --repo update-repo --keys offline-keys --rotate timestamp
```

`--rotate` takes `targets`, `snapshot` or `timestamp` (repeat it for more).
The new key is written to `offline-keys`: move it into the pipeline's
secret store in place of the old one, run the daily job there, and upload
the metadata. Panels trust the new key and stop trusting the old one as
soon as they see the new root.

The root key itself cannot be replaced this way. If it leaks, a new key
ceremony is needed, and every server needs the new `root.json`.

## Rehearsal

`test/release/rehearsal.sh` runs this runbook step by step on test
servers: the key ceremony, `make dist`, publishing to beta and promoting to
stable, the one-line install and the OS image, the daily job, withdrawing a
release and the yearly renewal with a replaced key. CI runs it ("release"
in "Run workflow"); run it before the first real release and after any
change to these steps.
