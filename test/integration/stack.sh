#!/usr/bin/env bash
# usage: sudo test/integration/stack.sh, on a disposable Ubuntu machine, never a customer server
# Installs the panel and its web stack once, recording what listens on port 443. CI runs it many
# times in a row to catch the rare "port 443 already in use" when Nginx first starts.
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WORK=$(mktemp -d /tmp/skpanel-stack.XXXXXX)
VERSION=1.0.0
ROOT_PASSWORD="Ci-Root-Pass-$(head -c 6 /dev/urandom | od -An -tx1 | tr -d ' \n')"
STATE="$WORK/session.json"
GO=${GO:-go}

# shellcheck source=test/integration/lib.sh
. "$REPO_ROOT/test/integration/lib.sh"

on_exit() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "---- diagnostics ----"
		journalctl -u skpanel-agent -u nginx --no-pager -n 80 2>&1 || true
		ss -ltnp 2>&1 || true
		ps -eo pid,ppid,user,lstart,args --sort=start_time 2>&1 | tail -n 60 || true
	fi
	exit "$status"
}
trap on_exit EXIT

[ "$(id -u)" -eq 0 ] || fail "run as root"
[ ! -e /opt/skpanel ] || fail "/opt/skpanel exists; this test is for disposable machines"

cd "$REPO_ROOT"
log "building $VERSION and the API client"
T=$(build_tarball "$REPO_ROOT" "$VERSION")
CGO_ENABLED=0 "$GO" build -o "$WORK/apiclient" ./test/integration/apiclient

log "installing and claiming"
mkdir -p "$WORK/install" && tar -C "$WORK/install" -xzf "$T"
"$WORK/install/skpanel_${VERSION}_linux_${ARCH}/install.sh"
wait_healthy "$VERSION"
echo "root:$ROOT_PASSWORD" | chpasswd
"$WORK/apiclient" claim --state "$STATE" --root-password "$ROOT_PASSWORD"
"$WORK/apiclient" login --state "$STATE"

log "web stack on $(os_name) ($ARCH)"
clear_runner_services
stack_install
systemctl is-active --quiet nginx || fail "Nginx is not running"
log "web stack install passed on $(os_name) ($ARCH)"
