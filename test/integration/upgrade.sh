#!/usr/bin/env bash
# Upgrade test on a disposable Ubuntu machine: install an earlier release,
# put a website with a database, cron job and site user on it, then upgrade
# with install.sh the way customers do, and check that nothing was lost and
# the new features work.
#
# usage: test/integration/upgrade.sh <previous version> <its git commit>
set -euo pipefail

PREV_VERSION=$1
PREV_COMMIT=$2
NEW_VERSION=9.9.9
REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WORK=$(mktemp -d /tmp/skpanel-upgrade.XXXXXX)
ROOT_PASSWORD="Ci-Root-Pass-$(head -c 6 /dev/urandom | od -An -tx1 | tr -d ' \n')"
STATE="$WORK/session.json"
SITE=keep.ci-test.example
SLUG=keepcitestexample
GO=${GO:-go}
DB=/var/lib/skpanel/state.db

log() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
fail() { printf '\n\033[1;31mFAIL: %s\033[0m\n' "$*" >&2; exit 1; }

on_exit() {
	status=$?
	if findmnt /etc/os-release >/dev/null 2>&1; then umount /etc/os-release || true; fi
	if [ "$status" -ne 0 ]; then
		echo "---- diagnostics ----"
		journalctl -u skpanel -u skpanel-agent --no-pager -n 120 2>&1 || true
	fi
	git -C "$REPO_ROOT" -c safe.directory="$REPO_ROOT" worktree remove --force "$WORK/prev" 2>/dev/null || true
	exit "$status"
}
trap on_exit EXIT

[ "$(id -u)" -eq 0 ] || fail "run as root"
[ ! -e /opt/skpanel ] || fail "/opt/skpanel exists; this test is for disposable machines"

tarball() { # source tree, version -> tarball
	local src=$1 v=$2 name="skpanel_${2}_linux_amd64" dir="$WORK/build/skpanel_${2}_linux_amd64"
	mkdir -p "$dir/systemd" "$dir/motd"
	(cd "$src" && CGO_ENABLED=0 "$GO" build -trimpath -ldflags "-s -w -X github.com/pragadeesh-seekahost/vps-panel/internal/version.Version=$v" -o "$dir/skpanel" ./cmd/skpanel)
	cp "$src/packaging/install.sh" "$dir/"
	cp "$src/packaging/systemd/"* "$dir/systemd/"
	cp "$src/packaging/motd/90-skpanel" "$dir/motd/"
	tar -C "$WORK/build" -czf "$WORK/$name.tar.gz" "$name"
	echo "$WORK/$name.tar.gz"
}
wait_healthy() { # version
	for _ in $(seq 1 60); do
		[ "$(curl -fsk https://127.0.0.1:8443/healthz 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin)["version"])' 2>/dev/null || true)" = "$1" ] && return 0
		sleep 1
	done
	fail "panel did not report healthy version $1"
}
# Row counts of every table but the ones that change by themselves.
counts() {
	python3 - "$DB" <<'PY'
import sqlite3, sys
db = sqlite3.connect("file:" + sys.argv[1] + "?mode=ro", uri=True)
volatile = ("session", "audit", "job", "metric", "alert", "login", "notification", "setting", "schema", "sqlite_", "goose", "migration", "rate", "site_stats", "site_usage")
for (t,) in db.execute("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name"):
    if not t.startswith(volatile):
        print(t, db.execute(f'SELECT COUNT(*) FROM "{t}"').fetchone()[0])
PY
}

cd "$REPO_ROOT"
log "building $PREV_VERSION from $PREV_COMMIT, and this version as $NEW_VERSION"
git -c safe.directory="$REPO_ROOT" worktree add --detach "$WORK/prev" "$PREV_COMMIT" >/dev/null
(cd "$WORK/prev/web" && npm ci --no-audit --no-fund >/dev/null && npm run build >/dev/null)
TPREV=$(tarball "$WORK/prev" "$PREV_VERSION")
TNEW=$(tarball "$REPO_ROOT" "$NEW_VERSION")
CGO_ENABLED=0 "$GO" build -o "$WORK/apiclient" ./test/integration/apiclient

log "an unsupported system is refused by the installer"
mkdir -p "$WORK/install-new" && tar -C "$WORK/install-new" -xzf "$TNEW"
printf 'ID=rocky\nVERSION_ID="9.4"\nPRETTY_NAME="Rocky Linux 9.4"\n' >"$WORK/fake-os-release"
mount --bind "$WORK/fake-os-release" /etc/os-release
if out=$("$WORK/install-new/skpanel_${NEW_VERSION}_linux_amd64/install.sh" 2>&1); then
	umount /etc/os-release
	fail "the installer accepted Rocky Linux 9.4: $out"
fi
umount /etc/os-release
case "$out" in
*"Rocky Linux 9.4"*"Ubuntu 22.04 LTS and Ubuntu 24.04 LTS"* | *"Ubuntu 22.04 LTS and Ubuntu 24.04 LTS"*"Rocky Linux 9.4"*) ;;
*) fail "the installer's refusal does not say why: $out" ;;
esac
[ ! -e /opt/skpanel ] || fail "the refused install left /opt/skpanel behind"
"$WORK/install-new/skpanel_${NEW_VERSION}_linux_amd64/skpanel" platform | grep -q "^ubuntu-" || fail "skpanel platform does not recognise this runner"

log "installing $PREV_VERSION and adding a website"
mkdir -p "$WORK/install-prev" && tar -C "$WORK/install-prev" -xzf "$TPREV"
"$WORK/install-prev/skpanel_${PREV_VERSION}_linux_amd64/install.sh"
wait_healthy "$PREV_VERSION"
echo "root:$ROOT_PASSWORD" | chpasswd
"$WORK/apiclient" claim --state "$STATE" --root-password "$ROOT_PASSWORD"
"$WORK/apiclient" login --state "$STATE"
"$WORK/apiclient" stack-install --state "$STATE"
grep -q "$SITE" /etc/hosts || echo "127.0.0.1 $SITE alias.$SITE up-node.ci-test.example" >>/etc/hosts
"$WORK/apiclient" site-create --state "$STATE" --domain "$SITE" --aliases "alias.$SITE"
"$WORK/apiclient" databases --state "$STATE" --domain "$SITE"
"$WORK/apiclient" cron --state "$STATE" --domain "$SITE"
"$WORK/apiclient" roles --state "$STATE" --domain "$SITE"
PUB=/home/s_$SLUG/public
printf 'upgrade-marker' >"$PUB/marker.txt"
printf '<?php echo "php-ok-" . PHP_VERSION;' >"$PUB/check.php"
chown "s_$SLUG:s_$SLUG" "$PUB/marker.txt" "$PUB/check.php"
[ "$(curl -fsS "http://$SITE/marker.txt")" = upgrade-marker ] || fail "site does not serve before the upgrade"
counts >"$WORK/before.txt"
cat "$WORK/before.txt"
grep -q '^sites 1$' "$WORK/before.txt" || fail "expected one site before the upgrade"

case "$PREV_VERSION" in
0.9.*)
	log "upgrading $PREV_VERSION -> $NEW_VERSION is refused, and $PREV_VERSION keeps running"
	if out=$("$WORK/install-new/skpanel_${NEW_VERSION}_linux_amd64/install.sh" 2>&1); then
		fail "the installer took over a $PREV_VERSION database: $out"
	fi
	case "$out" in
	*"0.9 test release"*) ;;
	*) fail "the installer's refusal does not say why: $out" ;;
	esac
	wait_healthy "$PREV_VERSION"
	[ "$(basename "$(readlink /opt/skpanel/current)")" = "$PREV_VERSION" ] || fail "current release is $(readlink /opt/skpanel/current)"
	[ ! -e "/opt/skpanel/releases/$NEW_VERSION" ] || fail "the refused install left its release behind"
	counts >"$WORK/after.txt"
	diff -u "$WORK/before.txt" "$WORK/after.txt" || fail "rows changed during the refused upgrade"
	[ "$(curl -fsS "http://$SITE/marker.txt")" = upgrade-marker ] || fail "site files after the refused upgrade"
	log "refused upgrade from $PREV_VERSION passed on $(sed -n 's/^PRETTY_NAME="\(.*\)"/\1/p' /etc/os-release)"
	exit 0
	;;
esac

log "upgrading $PREV_VERSION -> $NEW_VERSION with install.sh"
"$WORK/install-new/skpanel_${NEW_VERSION}_linux_amd64/install.sh"
wait_healthy "$NEW_VERSION"
[ "$(basename "$(readlink /opt/skpanel/current)")" = "$NEW_VERSION" ] || fail "current release is $(readlink /opt/skpanel/current)"

log "nothing was lost"
counts >"$WORK/after.txt"
# Every table that was there keeps exactly its rows; a table the upgrade
# adds (a new feature's) starts empty.
awk 'NR==FNR { seen[$1] = 1; next } seen[$1]' "$WORK/before.txt" "$WORK/after.txt" >"$WORK/after-known.txt"
diff -u "$WORK/before.txt" "$WORK/after-known.txt" || fail "rows changed during the upgrade"
awk 'NR==FNR { seen[$1] = 1; next } !seen[$1] && $2 != 0' "$WORK/before.txt" "$WORK/after.txt" >"$WORK/added.txt"
[ ! -s "$WORK/added.txt" ] || fail "tables added by the upgrade are not empty: $(cat "$WORK/added.txt")"
python3 - "$DB" <<'PY' || fail "database checks"
import sqlite3, sys
db = sqlite3.connect("file:" + sys.argv[1] + "?mode=ro", uri=True)
assert db.execute("PRAGMA integrity_check").fetchone()[0] == "ok"
bad = db.execute("PRAGMA foreign_key_check").fetchall()
assert not bad, bad
cols = [r[1] for r in db.execute("PRAGMA table_info(sites)")]
assert "app" in cols and "app_env" in cols, cols
PY
[ "$(curl -fsS "http://$SITE/marker.txt")" = upgrade-marker ] || fail "site files after the upgrade"
case "$(curl -fsS "http://alias.$SITE/check.php")" in
php-ok-*) ;;
*) fail "PHP through the alias after the upgrade" ;;
esac
"$WORK/apiclient" check --state "$STATE" --want-version "$NEW_VERSION"
"$WORK/apiclient" upgrade-check --state "$STATE" --domain "$SITE"
/opt/skpanel/current/skpanel doctor || fail "doctor reports failures after the upgrade"

log "upgrade from $PREV_VERSION passed on $(sed -n 's/^PRETTY_NAME="\(.*\)"/\1/p' /etc/os-release)"
