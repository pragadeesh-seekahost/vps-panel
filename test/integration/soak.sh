#!/usr/bin/env bash
# usage: sudo SOAK_MINUTES=300 SOAK_OUT=DIR test/integration/soak.sh, on a disposable Ubuntu machine, never a customer server
# Keeps a panel busy for hours like a real server, and checks that it stops growing (apiclient/soak.go).
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WORK=$(mktemp -d /tmp/skpanel-soak.XXXXXX)
VERSION=1.0.0
ROOT_PASSWORD="Ci-Root-Pass-$(head -c 6 /dev/urandom | od -An -tx1 | tr -d ' \n')"
STATE="$WORK/session.json"
GO=${GO:-go}
SOAK_MINUTES=${SOAK_MINUTES:-300}
SOAK_OUT=${SOAK_OUT:-/tmp/soak}

# shellcheck source=test/integration/lib.sh
. "$REPO_ROOT/test/integration/lib.sh"

on_exit() {
	status=$?
	journalctl -u skpanel -u skpanel-agent --no-pager >"$SOAK_OUT/panel.log" 2>&1 || true
	if [ "$status" -ne 0 ]; then
		echo "---- diagnostics ----"
		journalctl -u skpanel -u skpanel-agent --no-pager -n 120 2>&1 || true
		tail -n 20 "$WORK/smtpserver.log" 2>/dev/null || true
	fi
	if [ -n "${SMTP_PID:-}" ]; then kill "$SMTP_PID" 2>/dev/null || true; fi
	exit "$status"
}
trap on_exit EXIT

[ "$(id -u)" -eq 0 ] || fail "run as root"
[ ! -e /opt/skpanel ] || fail "/opt/skpanel exists; this test is for disposable machines"
mkdir -p "$SOAK_OUT"

cd "$REPO_ROOT"
log "building $VERSION, the API client and the test email service"
T=$(build_tarball "$REPO_ROOT" "$VERSION")
CGO_ENABLED=0 "$GO" build -o "$WORK/apiclient" ./test/integration/apiclient
CGO_ENABLED=0 "$GO" build -o "$WORK/smtpserver" ./test/integration/smtpserver

# The panel reads the trusted certificates when it starts, so the email service's CA comes first.
mkdir -p "$WORK/mailbox"
"$WORK/smtpserver" -name smtp.ci-test.example -pass 'ci mail:pass 1' -ca-out "$WORK/smtp-ca.pem" -dir "$WORK/mailbox" >"$WORK/smtpserver.log" 2>&1 &
SMTP_PID=$!
for _ in $(seq 1 50); do [ -s "$WORK/smtp-ca.pem" ] && break; sleep 0.2; done
[ -s "$WORK/smtp-ca.pem" ] || fail "test email service did not start"
cp "$WORK/smtp-ca.pem" /usr/local/share/ca-certificates/skpanel-test-smtp.crt
update-ca-certificates >/dev/null
echo "127.0.0.1 smtp.ci-test.example git.ci-test.example soak-app.ci-test.example soak-php.ci-test.example" >>/etc/hosts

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
install -d -m 0755 /run/sshd

log "busy like a real server for $SOAK_MINUTES minutes on $(os_name): two websites deploying from Git by themselves, email, backups, visitors"
START=$(date +%s)
"$WORK/apiclient" soak --state "$STATE" --minutes "$SOAK_MINUTES" --out "$SOAK_OUT"

log "no errors in the panel's log during the soak"
journalctl -u skpanel -u skpanel-agent --since "@$START" --no-pager -o cat | grep '"level":"ERROR"' >"$SOAK_OUT/errors.log" || true
[ ! -s "$SOAK_OUT/errors.log" ] || { head -n 20 "$SOAK_OUT/errors.log"; fail "$(wc -l <"$SOAK_OUT/errors.log") errors in the panel's log"; }
log "the panel stayed steady for $SOAK_MINUTES minutes on $(os_name)"
