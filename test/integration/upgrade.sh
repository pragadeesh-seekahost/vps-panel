#!/usr/bin/env bash
# usage: test/integration/upgrade.sh <previous version> <its git commit>, on a disposable Ubuntu machine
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

# shellcheck source=test/integration/lib.sh
. "$REPO_ROOT/test/integration/lib.sh"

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
TPREV=$(build_tarball "$WORK/prev" "$PREV_VERSION")
TNEW=$(build_tarball "$REPO_ROOT" "$NEW_VERSION")
CGO_ENABLED=0 "$GO" build -o "$WORK/apiclient" ./test/integration/apiclient

log "an unsupported system is refused by the installer"
mkdir -p "$WORK/install-new" && tar -C "$WORK/install-new" -xzf "$TNEW"
printf 'ID=rocky\nVERSION_ID="9.4"\nPRETTY_NAME="Rocky Linux 9.4"\n' >"$WORK/fake-os-release"
mount --bind "$WORK/fake-os-release" /etc/os-release
if out=$("$WORK/install-new/skpanel_${NEW_VERSION}_linux_${ARCH}/install.sh" 2>&1); then
	umount /etc/os-release
	fail "the installer accepted Rocky Linux 9.4: $out"
fi
umount /etc/os-release
case "$out" in
*"Rocky Linux 9.4"*"Ubuntu 22.04 LTS, Ubuntu 24.04 LTS and Ubuntu 26.04 LTS"* | *"Ubuntu 22.04 LTS, Ubuntu 24.04 LTS and Ubuntu 26.04 LTS"*"Rocky Linux 9.4"*) ;;
*) fail "the installer's refusal does not say why: $out" ;;
esac
[ ! -e /opt/skpanel ] || fail "the refused install left /opt/skpanel behind"
"$WORK/install-new/skpanel_${NEW_VERSION}_linux_${ARCH}/skpanel" platform | grep -q "^ubuntu-" || fail "skpanel platform does not recognise this runner"

log "installing $PREV_VERSION and adding a website"
mkdir -p "$WORK/install-prev" && tar -C "$WORK/install-prev" -xzf "$TPREV"
"$WORK/install-prev/skpanel_${PREV_VERSION}_linux_${ARCH}/install.sh"
wait_healthy "$PREV_VERSION"
echo "root:$ROOT_PASSWORD" | chpasswd
"$WORK/apiclient" claim --state "$STATE" --root-password "$ROOT_PASSWORD"
"$WORK/apiclient" login --state "$STATE"
stack_install
grep -q "$SITE" /etc/hosts || echo "127.0.0.1 $SITE alias.$SITE up-node.ci-test.example up-py.ci-test.example" >>/etc/hosts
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
	if out=$("$WORK/install-new/skpanel_${NEW_VERSION}_linux_${ARCH}/install.sh" 2>&1); then
		fail "the installer took over a $PREV_VERSION database: $out"
	fi
	case "$out" in
	*"0.9 test release"*) ;;
	*) fail "the installer's refusal does not say why: $out" ;;
	esac
	wait_healthy "$PREV_VERSION"
	[ "$(current)" = "$PREV_VERSION" ] || fail "current release is $(current)"
	[ ! -e "/opt/skpanel/releases/$NEW_VERSION" ] || fail "the refused install left its release behind"
	counts >"$WORK/after.txt"
	diff -u "$WORK/before.txt" "$WORK/after.txt" || fail "rows changed during the refused upgrade"
	[ "$(curl -fsS "http://$SITE/marker.txt")" = upgrade-marker ] || fail "site files after the refused upgrade"
	log "refused upgrade from $PREV_VERSION passed on $(os_name)"
	exit 0
	;;
esac

"$WORK/apiclient" legacy-app --state "$STATE"
"$WORK/apiclient" keep-plan --state "$STATE" --domain "$SITE"
counts >"$WORK/before.txt"

log "upgrading $PREV_VERSION -> $NEW_VERSION with install.sh"
"$WORK/install-new/skpanel_${NEW_VERSION}_linux_${ARCH}/install.sh"
wait_healthy "$NEW_VERSION"
[ "$(current)" = "$NEW_VERSION" ] || fail "current release is $(current)"

log "nothing was lost"
counts >"$WORK/after.txt"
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
"$WORK/apiclient" repair-after-update --state "$STATE" --want-version "$NEW_VERSION"
grep -q "unix:/run/php/skp-$SLUG-php" "/etc/nginx/skpanel/sites/$SLUG.conf" || fail "the repair after the upgrade did not rewrite the site's configuration"
case "$(curl -fsS "http://alias.$SITE/check.php")" in
php-ok-*) ;;
*) fail "PHP after the repair that follows the upgrade" ;;
esac
"$WORK/apiclient" upgrade-check --state "$STATE" --domain "$SITE"
/opt/skpanel/current/skpanel doctor || fail "doctor reports failures after the upgrade"
"$WORK/apiclient" plan-kept --state "$STATE" --domain "$SITE"

log "going back by hand: skpanel update rollback $NEW_VERSION -> $PREV_VERSION keeps the data readable"
out=$(/opt/skpanel/current/skpanel update rollback) || fail "rollback: $out"
case "$out" in
*"$PREV_VERSION"*) ;;
*) fail "rollback went elsewhere: $out" ;;
esac
wait_healthy "$PREV_VERSION"
[ "$(current)" = "$PREV_VERSION" ] || fail "current is $(current) after the rollback"
"$WORK/apiclient" plan-kept --state "$STATE" --domain "$SITE"
[ "$(curl -fsS "http://$SITE/marker.txt")" = upgrade-marker ] || fail "site files after the rollback"
php_ok=
for _ in $(seq 1 120); do
	case "$(curl -fsS "http://alias.$SITE/check.php" 2>/dev/null)" in
	php-ok-*) php_ok=1 && break ;;
	esac
	sleep 1
done
[ -n "$php_ok" ] || fail "PHP after the rollback to $PREV_VERSION"

log "upgrade from $PREV_VERSION passed on $(os_name)"
