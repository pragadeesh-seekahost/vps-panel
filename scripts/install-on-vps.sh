#!/usr/bin/env bash
# Copy a release tarball to a disposable test VPS over SSH, install it and run
# the health check. Never point this at a customer server.
#
#   scripts/install-on-vps.sh root@203.0.113.10 dist/skpanel_1.0.0_linux_amd64.tar.gz
set -euo pipefail

if [ $# -ne 2 ]; then
	echo "usage: $0 user@host path/to/skpanel_<version>_linux_<arch>.tar.gz" >&2
	exit 2
fi
HOST=$1
TARBALL=$2
[ -f "$TARBALL" ] || { echo "no such file: $TARBALL" >&2; exit 1; }
NAME=$(basename "$TARBALL" .tar.gz)

scp -q "$TARBALL" "$HOST:/tmp/$NAME.tar.gz"
# shellcheck disable=SC2029 # expand $NAME locally on purpose
ssh "$HOST" "set -e
	cd /tmp && rm -rf '$NAME' && tar -xzf '$NAME.tar.gz'
	sudo './$NAME/install.sh'
	sudo /opt/skpanel/current/skpanel doctor"
echo
echo "Open https://${HOST#*@}:8443 and claim the server with the code above (or the root password)."
