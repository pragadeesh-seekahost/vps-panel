#!/usr/bin/env bash
# TEMPORARY: what ondrej/php publishes for this Ubuntu release.
set -u
. /etc/os-release
for arch in amd64 arm64; do
	B=https://ppa.launchpadcontent.net/ondrej/php/ubuntu/dists/$VERSION_CODENAME
	echo "ppa-probe $VERSION_CODENAME Release: $(curl -s $B/Release | grep -m1 '^Date:')"
	curl -s $B/main/binary-$arch/Packages.xz | xz -dc 2>/dev/null > /tmp/ppa-$arch || curl -s $B/main/binary-$arch/Packages.gz | gzip -dc > /tmp/ppa-$arch
	for v in 8.2 8.3 8.4; do
		echo "ppa-probe $arch $v: $(awk -v v="php$v-" '/^Package: /{if (index($2,v)==1) print substr($2,length(v)+1)}' /tmp/ppa-$arch | sort -u | tr '\n' ' ')"
	done
	echo "ppa-probe $arch php8.3-fpm: $(awk '/^Package: php8.3-fpm$/{f=1} f&&/^(Version|Depends):/{print} f&&/^$/{exit}' /tmp/ppa-$arch | tr '\n' ' ')"
done
