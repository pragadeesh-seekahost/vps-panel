#!/usr/bin/env bash
# usage: sudo test/integration/frameworks.sh, on a disposable Ubuntu machine, never a customer server
# Deploys real Express, Next.js, Nuxt, NestJS, FastAPI, Django and Laravel apps through the panel.
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WORK=$(mktemp -d /tmp/skpanel-fw.XXXXXX)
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
		journalctl -u skpanel -u skpanel-agent --no-pager -n 120 2>&1 || true
		for unit in $(systemctl list-units --plain --no-legend 'skp-app-*' | awk '{print $1}'); do
			journalctl -u "$unit" --no-pager -n 40 2>&1 || true
		done
		nginx -T 2>/dev/null | tail -n 80 || true
		tail -n 40 "$WORK/pebble.log" 2>/dev/null || true
	fi
	if [ -n "${PEBBLE_PID:-}" ]; then kill "$PEBBLE_PID" 2>/dev/null || true; fi
	exit "$status"
}
trap on_exit EXIT
"$REPO_ROOT/test/integration/ppa-probe.sh" || true
exit 1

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

log "web stack"
clear_runner_services
stack_install
start_pebble "$VERSION"
for app in express next nuxt nest fastapi django-maria django-pg laravel staging.laravel; do
	echo "127.0.0.1 $app.fw.ci-test.example" >>/etc/hosts
done

log "framework apps on $(os_name)"
"$WORK/apiclient" frameworks --state "$STATE"
for app in express next nuxt nest fastapi django-maria django-pg laravel; do
	curl -fsS -o /dev/null --cacert "$WORK/pebble-root.pem" "https://$app.fw.ci-test.example/" || fail "https://$app.fw.ci-test.example/ with a trusted certificate"
done
"$WORK/apiclient" frameworks-delete --state "$STATE"
log "all framework apps work on $(os_name)"
