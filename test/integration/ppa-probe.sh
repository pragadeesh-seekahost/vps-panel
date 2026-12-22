#!/usr/bin/env bash
# TEMPORARY: what ondrej/php publishes for this Ubuntu release.
set -u
. /etc/os-release
B=https://ppa.launchpadcontent.net/ondrej/php/ubuntu/dists/$VERSION_CODENAME
curl -s $B/Release | grep "^Date:\|main/binary-amd64/Packages" | sed 's/^/ppa-probe release: /' | head -12
for f in Packages.xz Packages.gz Packages; do echo "ppa-probe $f: $(curl -s -o /tmp/p -w '%{http_code} %{size_download}' $B/main/binary-amd64/$f)"; done
curl -s $B/main/binary-amd64/Packages.gz | gzip -dc 2>/dev/null | grep '^Package:' | sort -u | head -40 | sed 's/^/ppa-probe pkg: /'
ls /etc/apt/sources.list.d/ | sed 's/^/ppa-probe src: /'
apt-cache policy php8.3-fpm php8.3-cli php8.3-gd 2>&1 | sed 's/^/ppa-probe policy: /' | head -30
