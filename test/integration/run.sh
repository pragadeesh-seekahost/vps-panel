#!/usr/bin/env bash
# usage: sudo test/integration/run.sh, on a disposable Ubuntu machine, never a customer server
set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WORK=$(mktemp -d /tmp/skpanel-it.XXXXXX)
UPDATE_PORT=8099
UPDATE_URL="https://updates.ci-test.example:$UPDATE_PORT"
ROOT_PASSWORD="Ci-Root-Pass-$(head -c 6 /dev/urandom | od -An -tx1 | tr -d ' \n')"
STATE="$WORK/session.json"
GO=${GO:-go}

# shellcheck source=test/integration/lib.sh
. "$REPO_ROOT/test/integration/lib.sh"

on_exit() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "---- diagnostics ----"
		systemctl --no-pager status skpanel skpanel-agent skpanel-update.timer 2>&1 | tail -n 60 || true
		journalctl -u skpanel -u skpanel-agent -u skpanel-update-now --no-pager -n 80 2>&1 || true
		cat /var/lib/skpanel/update/status.json 2>/dev/null || true
		nginx -T 2>/dev/null | tail -n 80 || true
		journalctl -u nginx --no-pager -n 30 2>&1 || true
		ss -ltnp 2>&1 || true
		tail -n 40 "$WORK/pebble.log" 2>/dev/null || true
		tail -n 20 "$WORK/s3server.log" 2>/dev/null || true
		tail -n 20 "$WORK/smtpserver.log" 2>/dev/null || true
		tail -n 20 "$WORK/updates.ci-test.example.log" 2>/dev/null || true
		journalctl -t postfix/smtp -t postfix/qmgr -t postfix/master --no-pager -n 40 2>&1 || true
	fi
	if [ -n "${HTTP_PID:-}" ]; then kill "$HTTP_PID" 2>/dev/null || true; fi
	if [ -n "${PEBBLE_PID:-}" ]; then kill "$PEBBLE_PID" 2>/dev/null || true; fi
	if [ -n "${S3_PID:-}" ]; then kill "$S3_PID" 2>/dev/null || true; fi
	if [ -n "${SMTP_PID:-}" ]; then kill "$SMTP_PID" 2>/dev/null || true; fi
	exit "$status"
}
trap on_exit EXIT

[ "$(id -u)" -eq 0 ] || fail "run as root"
if [ -e /opt/skpanel ] && [ -z "${SKPANEL_IT_REINSTALL:-}" ]; then
	fail "/opt/skpanel exists; this test is for disposable machines (set SKPANEL_IT_REINSTALL=1 to override)"
fi

cd "$REPO_ROOT"
build() { build_tarball "$REPO_ROOT" "$1" "$WORK/repo/metadata/1.root.json"; }
publish() {
	local v=$1 t=$2
	shift 2
	"$WORK/skpanel-release" publish --repo "$WORK/repo" --keys "$WORK/keys" --url "$UPDATE_URL" --channel stable --version "$v" --artifact "$ARCH=$t" "$@" >/dev/null
}
# Output is captured first, so an early-exiting grep cannot SIGPIPE the command.
expect_output() {
	local pattern=$1 out
	shift
	out=$("$@" 2>&1) || fail "$* exited with an error: $out"
	case "$out" in
	*"$pattern"*) ;;
	*) fail "$*: expected \"$pattern\" in: $out" ;;
	esac
}

log "building the release tool, API client and a signed update repository"
CGO_ENABLED=0 "$GO" build -o "$WORK/skpanel-release" ./cmd/skpanel-release
CGO_ENABLED=0 "$GO" build -o "$WORK/apiclient" ./test/integration/apiclient
"$WORK/skpanel-release" init --repo "$WORK/repo" --keys "$WORK/keys" >/dev/null

# The update server, over HTTPS as a real one is, under its own name. The panel reads the trusted
# certificates when it starts, so this one and the test email service's are trusted before the
# panel is installed.
serve_https updates.ci-test.example "$UPDATE_PORT" "$WORK/repo"
HTTP_PID=$HTTPS_PID

# The test email service website email goes out through.
CGO_ENABLED=0 "$GO" build -o "$WORK/smtpserver" ./test/integration/smtpserver
mkdir -p "$WORK/mailbox"
touch "$WORK/smtp-busy"
"$WORK/smtpserver" -name smtp.ci-test.example -pass 'ci mail:pass 1' -ca-out "$WORK/smtp-ca.pem" -dir "$WORK/mailbox" -busy-file "$WORK/smtp-busy" >"$WORK/smtpserver.log" 2>&1 &
SMTP_PID=$!
for _ in $(seq 1 50); do [ -s "$WORK/smtp-ca.pem" ] && break; sleep 0.2; done
[ -s "$WORK/smtp-ca.pem" ] || fail "test email service did not start"
cp "$WORK/smtp-ca.pem" /usr/local/share/ca-certificates/skpanel-test-smtp.crt
update-ca-certificates >/dev/null
grep -q "smtp.ci-test.example" /etc/hosts || echo "127.0.0.1 smtp.ci-test.example" >>/etc/hosts

V1=1.0.0 V2=1.0.1 VBAD=1.0.2 V3=1.0.3
T1=$(build $V1)
T2=$(build $V2)
T3=$(build $V3)
T5=$(build 1.0.5)
TBAD=$(build $VBAD)
mkdir -p "$WORK/bad" && tar -C "$WORK/bad" -xzf "$TBAD"
# shellcheck disable=SC2016 # $1 belongs to the generated script
printf '#!/bin/sh\nif [ "$1" = version ]; then echo "skpanel %s (commit ci, built now)"; exit 0; fi\necho "simulated crash" >&2\nexit 1\n' "$VBAD" >"$WORK/bad/skpanel_${VBAD}_linux_${ARCH}/skpanel"
tar -C "$WORK/bad" -czf "$TBAD" "skpanel_${VBAD}_linux_${ARCH}"
# A real update server always offers the installed release.
publish $V1 "$T1"

log "installing $V1 with the one-line install command, as a customer would"
curl -fsSL "$UPDATE_URL/install.sh" | bash
wait_healthy $V1
grep -qF "metadata_url = \"$UPDATE_URL/metadata\"" /etc/skpanel/config.toml || fail "the panel does not update from where it was installed from: $(grep _url /etc/skpanel/config.toml)"
[ "$(current)" = $V1 ] || fail "current is $(current)"
[ "$(command -v skpanel)" = /usr/local/bin/skpanel ] || fail "skpanel is not on PATH"
[ "$(systemctl is-enabled skpanel-update.timer)" = enabled ] || fail "update timer not enabled"
systemctl is-active --quiet skpanel-update.timer || fail "update timer not active: $(systemctl show -p ActiveState,SubState skpanel-update.timer)"
MOTD=$(sh /etc/update-motd.d/90-skpanel)
case "$MOTD" in
*"Claim code:"*) ;;
*) fail "login message does not show the claim code: $MOTD" ;;
esac
/opt/skpanel/current/skpanel doctor || fail "doctor reports failures"

log "file ownership and permissions"
[ "$(stat -c %U:%a /var/lib/skpanel/state.db)" = "skpanel:600" ] || fail "state.db is $(stat -c %U:%a /var/lib/skpanel/state.db)"
[ "$(stat -c %U:%a /var/lib/skpanel/secret.key)" = "skpanel:600" ] || fail "secret.key permissions"
[ "$(stat -c %U:%G:%a /run/skpanel/agent.sock)" = "root:skpanel:660" ] || fail "agent socket is $(stat -c %U:%G:%a /run/skpanel/agent.sock)"
[ "$(ps -o user= -C skpanel | sort -u | tr '\n' ' ')" = "root skpanel " ] || fail "process users: $(ps -o user=,args= -C skpanel)"

log "claiming with the root password"
echo "root:$ROOT_PASSWORD" | chpasswd
"$WORK/apiclient" claim --state "$STATE" --root-password "$ROOT_PASSWORD"
"$WORK/apiclient" check --state "$STATE" --want-version $V1
"$WORK/apiclient" service --state "$STATE" --unit cron --action restart
"$WORK/apiclient" login --state "$STATE"

log "monitoring: stored metrics, journal logs, alert rules"
"$WORK/apiclient" monitoring --state "$STATE"
[ "$(stat -c %U:%a /var/lib/skpanel/metrics.db)" = "skpanel:600" ] || fail "metrics.db permissions"
expect_output "already claimed" /opt/skpanel/current/skpanel claim-token

log "web stack: install Nginx, PHP and MariaDB through the panel"
clear_runner_services
stack_install
nginx -t 2>&1 || fail "nginx config invalid after install"
systemctl is-active --quiet mariadb || fail "MariaDB not running"
[ ! -e /etc/nginx/sites-enabled/default ] || fail "Ubuntu's default site still enabled"

log "sites: create, isolation, aliases, delete"
SITE=shop.ci-test.example
OTHER=blog.ci-test.example
grep -q "$SITE" /etc/hosts || echo "127.0.0.1 $SITE www.$SITE alias.$SITE new.$SITE $OTHER" >>/etc/hosts
"$WORK/apiclient" site-create --state "$STATE" --domain "$SITE" --aliases "alias.$SITE"
"$WORK/apiclient" site-create --state "$STATE" --domain "$OTHER"
U1=s_shopcitestexample
U2=s_blogcitestexample
[ "$(stat -c %U:%G:%a "/home/$U1")" = "root:$U1:750" ] || fail "site home is $(stat -c %U:%G:%a "/home/$U1")"
[ "$(stat -c %U:%a "/home/$U1/public")" = "$U1:750" ] || fail "docroot ownership"
expect_output "Your site is ready" curl -fsS "http://$SITE/"
expect_output "Your site is ready" curl -fsS "http://alias.$SITE/"
[ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "http://www.$SITE/x")" = "301 http://$SITE/x" ] || fail "www does not redirect to the apex"
[ "$(curl -s -o /dev/null -w '%{http_code}' -H 'Host: unknown.example' http://127.0.0.1/)" = 404 ] || fail "unknown host is not refused"
cat >"/home/$U1/public/who.php" <<'PHP'
<?php
echo "user=", posix_getpwuid(posix_geteuid())["name"], "\n";
echo is_readable("/home/s_blogcitestexample/public/index.html") ? "other-site=READABLE" : "other-site=blocked", "\n";
echo @file_get_contents("/etc/shadow") === false ? "shadow=blocked" : "shadow=READABLE", "\n";
PHP
chown "$U1:$U1" "/home/$U1/public/who.php"
WHO=$(curl -fsS "http://$SITE/who.php")
case "$WHO" in *"user=$U1"*"other-site=blocked"*"shadow=blocked"*) ;; *) fail "site isolation: $WHO" ;; esac
if su -s /bin/sh "$U1" -c "cat /home/$U2/public/index.html" >/dev/null 2>&1; then fail "$U1 can read $U2's files"; fi
ln -s "/home/$U2/public/index.html" "/home/$U1/public/leak.html" && chown -h "$U1:$U1" "/home/$U1/public/leak.html"
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://$SITE/leak.html")" != 200 ] || fail "a symlink exposed another site's file"
"$WORK/apiclient" site-update --state "$STATE" --domain "$OTHER" --aliases "www2.$OTHER"
"$WORK/apiclient" site-delete --state "$STATE" --domain "$OTHER"
if id "$U2" >/dev/null 2>&1; then fail "deleted site's user still exists"; fi
[ ! -e "/home/$U2" ] || fail "deleted site's files still exist"

log "certificates from a local ACME server (Pebble)"
start_pebble $V1
"$WORK/apiclient" site-ssl --state "$STATE" --domain "$SITE"
expect_output "Your site is ready" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"
[ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "http://$SITE/y")" = "301 https://$SITE/y" ] || fail "HTTP does not redirect to HTTPS"
[ "$(stat -c %U:%a /etc/ssl/skpanel/shopcitestexample/privkey.pem)" = "root:600" ] || fail "certificate key permissions"
"$WORK/apiclient" site-update --state "$STATE" --domain "$SITE" --aliases "alias.$SITE new.$SITE"
expect_output "Your site is ready" curl -fsS --cacert "$WORK/pebble-root.pem" "https://new.$SITE/"

log "phase 4: databases, cron, files, SSH/SFTP and site-scoped users"
"$WORK/apiclient" databases --state "$STATE" --domain "$SITE"
read -r DB_NAME DB_USER DB_PASS </tmp/skpanel-it-db.txt
cat >"/home/$U1/public/db.php" <<PHP
<?php
\$db = new mysqli('localhost', '$DB_USER', '$DB_PASS', '$DB_NAME');
echo \$db->query("SELECT body FROM notes WHERE id = 1")->fetch_row()[0];
PHP
chown "$U1:$U1" "/home/$U1/public/db.php"
expect_output "imported over the panel" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/db.php"
"$WORK/apiclient" cron --state "$STATE" --domain "$SITE"
crontab -u "$U1" -l | grep -q "echo cron-ok" || fail "cron job missing from the site user's crontab"
"$WORK/apiclient" files --state "$STATE" --domain "$SITE"
[ "$(stat -c %U "/home/$U1/public/info.php")" = "$U1" ] || fail "uploaded file not owned by the site user"
[ ! -e /etc/passwd-panel ] || fail "a file operation escaped the site"
"$WORK/apiclient" ssh --state "$STATE" --domain "$SITE" --key "$WORK/site_key"
systemctl is-active --quiet ssh || systemctl start ssh || systemctl start ssh.socket
SFTP_OUT=$(printf 'pwd\nls\ncd /etc\nls\n' | sftp -b - -i "$WORK/site_key" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o BatchMode=yes "$U1@127.0.0.1" 2>&1) || true
case "$SFTP_OUT" in *"/public"*"info.php"*) ;; *) fail "SFTP login: $SFTP_OUT" ;; esac
case "$SFTP_OUT" in *"passwd"*) fail "SFTP user escaped the chroot: $SFTP_OUT" ;; esac
if ssh -i "$WORK/site_key" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o BatchMode=yes "$U1@127.0.0.1" id 2>/dev/null | grep -q uid=; then
	fail "SFTP-only user got a shell"
fi
# sshd -T needs /run/sshd, which socket-activated sshd (24.04, 26.04) has only while it runs.
install -d -m 0755 /run/sshd
# sed reads all of sshd's output: grep -q would stop at the match, and pipefail would count sshd's SIGPIPE.
ROOT_CHROOT=$(sshd -T -C user=root,host=ci,addr=127.0.0.1 | sed -n 's/^chrootdirectory //p')
[ "$ROOT_CHROOT" = none ] || fail "panel changed root's SSH settings: chrootdirectory is '$ROOT_CHROOT'"
"$WORK/apiclient" roles --state "$STATE" --domain "$SITE"

log "phase 5: one-click WordPress"
"$WORK/apiclient" wordpress --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"
[ -f "/usr/local/lib/skpanel/wp-cli-2.12.0.phar" ] || fail "WP-CLI not installed in its pinned location"
[ "$(stat -c %U "/home/$U1/public/wp-config.php")" = "$U1" ] || fail "WordPress files not owned by the site user"
install -o "$U1" -g "$U1" -d "/home/$U1/public/wp-content/uploads/2026"
printf '<?php echo "RAN";' >"/home/$U1/public/wp-content/uploads/2026/evil.php"
chown "$U1:$U1" "/home/$U1/public/wp-content/uploads/2026/evil.php"
[ "$(curl -s -o /dev/null -w '%{http_code}' --cacert "$WORK/pebble-root.pem" "https://$SITE/wp-content/uploads/2026/evil.php")" = 403 ] || fail "PHP in uploads was executed"
rm -f "/home/$U1/public/wp-content/uploads/2026/evil.php"

log "redirects per site"
"$WORK/apiclient" redirects --state "$STATE" --domain "$SITE"

log "visitor stats per site, from its own web server log"
"$WORK/apiclient" stats --state "$STATE" --domain "$SITE"

log "disk usage per site, measured as the site's own user"
head -c 8M /dev/urandom >"/home/$U1/public/ci-usage.bin"
ln "/home/$U1/public/ci-usage.bin" "/home/$U1/public/ci-usage-link.bin"
ln -s /usr "/home/$U1/public/ci-usr"
chown -h "$U1:$U1" "/home/$U1/public/ci-usage.bin" "/home/$U1/public/ci-usr"
"$WORK/apiclient" usage --state "$STATE" --domain "$SITE"
rm -f "/home/$U1/public/ci-usage.bin" "/home/$U1/public/ci-usage-link.bin" "/home/$U1/public/ci-usr"

log "PHP settings per site"
"$WORK/apiclient" php-settings --state "$STATE" --domain "$SITE"
rm -f "/home/$U1/public/ci-ini.php"

log "phpMyAdmin with one-click sign-in"
"$WORK/apiclient" phpmyadmin --state "$STATE" --domain "$SITE"
# Set up wherever the PHP it runs on is offered; the apiclient checks the panel says why otherwise.
if [ -e /usr/local/lib/skpanel/phpmyadmin/pma ]; then
	[ "$(stat -c '%U %a' /run/php/skpanel-pma-php*.sock)" = "skpanel 600" ] || fail "phpMyAdmin's socket is open to other users"
	[ "$(stat -c '%U %G %a' /usr/local/lib/skpanel/phpmyadmin/pma/config.inc.php)" = "root skpanel-pma 640" ] || fail "phpMyAdmin's configuration is readable by others"
	[ ! -e /usr/local/lib/skpanel/phpmyadmin/pma/setup ] || fail "phpMyAdmin's setup wizard was left in place"
fi
[ -z "$(mariadb -N -e "SELECT User FROM mysql.user WHERE User LIKE 'skppma%'")" ] || fail "a phpMyAdmin login was left behind after signing out"

log "terminals in the browser (website and root)"
"$WORK/apiclient" terminal --state "$STATE" --domain "$SITE"

log "Node.js and Python apps"
grep -q "node.ci-test.example" /etc/hosts || echo "127.0.0.1 node.ci-test.example py.ci-test.example" >>/etc/hosts
"$WORK/apiclient" apps --state "$STATE"
expect_output "proto=https" curl -fsS --cacert "$WORK/pebble-root.pem" "https://node.ci-test.example/"
[ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "http://node.ci-test.example/x")" = "301 https://node.ci-test.example/x" ] || fail "the app site does not redirect to HTTPS"

log "your own SSL certificate"
"$WORK/apiclient" custom-cert --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "every PHP version (Ubuntu's own and from ondrej/php): HTTP, HTTPS, WordPress, moving between versions"
grep -q "php81.ci-test.example" /etc/hosts || echo "127.0.0.1 php81.ci-test.example php82.ci-test.example php83.ci-test.example php84.ci-test.example php85.ci-test.example" >>/etc/hosts
"$WORK/apiclient" php-matrix --state "$STATE" --domain ci-test.example
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "phase 6: firewall, Fail2ban, SSH settings, security score"
"$WORK/apiclient" security --state "$STATE"
curl -sk -o /dev/null -X POST -H 'Content-Type: application/json' -H 'Origin: https://127.0.0.1:8443' \
	-d '{"email":"intruder@ci.example.com","password":"wrong-password-123"}' https://127.0.0.1:8443/api/v1/auth/login || true
fail2ban-regex /var/log/skpanel/auth.log /etc/fail2ban/filter.d/skpanel.conf | grep -Eq 'Lines: .* [1-9][0-9]* matched' ||
	fail "Fail2ban's panel filter does not match failed sign-ins"
curl -s -o /dev/null --cacert "$WORK/pebble-root.pem" --data 'log=cimanager&pwd=wrong-password' "https://$SITE/wp-login.php" || true
fail2ban-regex "/var/log/nginx/skp-${U1#s_}.access.log" /etc/fail2ban/filter.d/skpanel-wordpress.conf | grep -Eq 'Lines: .* [1-9][0-9]* matched' ||
	fail "Fail2ban's WordPress filter does not match failed logins"
fail2ban-client set skpanel banip 198.51.100.77 >/dev/null
"$WORK/apiclient" fail2ban-unban --state "$STATE" --ip 198.51.100.77

log "phase 6: malware scans"
"$WORK/apiclient" malware --state "$STATE" --domain "$SITE"

log "log rotation: site and panel logs cannot fill the disk"
SLUG=shopcitestexample
for rule in /etc/logrotate.d/skpanel /etc/logrotate.d/skpanel-site-$SLUG; do
	[ -f "$rule" ] || fail "missing log rotation rule $rule"
	logrotate -d "$rule" >"$WORK/logrotate.txt" 2>&1 || fail "logrotate rejects $rule: $(cat "$WORK/logrotate.txt")"
	! grep -qi '^error' "$WORK/logrotate.txt" || fail "logrotate errors in $rule: $(grep -i '^error' "$WORK/logrotate.txt")"
done
PHPLOG=/home/s_$SLUG/logs/php-error.log
head -c 25M /dev/zero >"$PHPLOG"
chown "s_$SLUG:s_$SLUG" "$PHPLOG"
logrotate -s "$WORK/logrotate.state" /etc/logrotate.d/skpanel-site-$SLUG || fail "rotating the site's logs failed"
if [ ! -f "$PHPLOG.1.gz" ] || [ -s "$PHPLOG" ]; then
	fail "the 25 MB PHP error log was not rotated: $(ls -la /home/s_$SLUG/logs)"
fi
[ "$(stat -c %U "$PHPLOG.1.gz")" = "s_$SLUG" ] || fail "the rotated log is not the site user's"

log "a nearly full disk: jobs refuse with the reason; websites keep working"
FREE=$(df --output=avail -B1 /home | tail -n 1 | tr -d ' ')
FILL=$((FREE - 600 * 1048576))
[ "$FILL" -gt 0 ] || fail "not enough disk on this runner to test a full disk"
fallocate -l "$FILL" /home/skpanel-ci-filler
"$WORK/apiclient" no-space --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"
rm -f /home/skpanel-ci-filler
"$WORK/apiclient" space-ok --state "$STATE" --domain "$SITE"

log "repair: configuration changed outside the panel is found and put back"
"$WORK/apiclient" repair --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "phase 7: backups and restore"
"$WORK/apiclient" backups --state "$STATE" --domain "$SITE"
"$WORK/apiclient" apps-backup --state "$STATE"

log "PostgreSQL: install, a site's databases and users, isolation, export/import, backup/restore"
"$WORK/apiclient" postgres --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "staging copy: files and databases copied, hidden from search engines, pushed back after a safety backup"
grep -q "staging.$SITE" /etc/hosts || echo "127.0.0.1 staging.$SITE" >>/etc/hosts
"$WORK/apiclient" staging --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "phase 7: offsite backups (S3-compatible server and SFTP)"
(cd "$REPO_ROOT/test/integration/s3server" && "$GO" build -o "$WORK/s3server" .)
"$WORK/s3server" -addr 127.0.0.1:9000 -cert-out "$WORK/s3.pem" >"$WORK/s3server.log" 2>&1 &
S3_PID=$!
for _ in $(seq 1 50); do [ -s "$WORK/s3.pem" ] && break; sleep 0.2; done
[ -s "$WORK/s3.pem" ] || fail "test S3 server did not start"
cp "$WORK/s3.pem" /usr/local/share/ca-certificates/skpanel-test-s3.crt
update-ca-certificates >/dev/null
id skpbackup >/dev/null 2>&1 || useradd --create-home --shell /bin/bash skpbackup
"$WORK/apiclient" remote-backups --state "$STATE" --domain "$SITE" --sftp-user skpbackup

log "website email: Postfix sends every website's email through an email service (a local test one)"
"$WORK/apiclient" mail --state "$STATE" --domain "$SITE" --mail-dir "$WORK/mailbox" --mail-busy "$WORK/smtp-busy"

log "Git deploy: apps and a PHP site deploy from a Git host on this server, over SSH with the deploy key and over https"
grep -q "deploy.ci-test.example" /etc/hosts || echo "127.0.0.1 deploy.ci-test.example deploy-py.ci-test.example deploy-php.ci-test.example git.ci-test.example" >>/etc/hosts
"$WORK/apiclient" deploy --state "$STATE"

log "text that visitors, site users and logs control is shown as plain text in the browser test below"
XSS='"><img src=x onerror=alert(1)><svg onload=alert(2)>'
touch "/home/$U1/public/$XSS.php" && chown "$U1:$U1" "/home/$U1/public/$XSS.php"
curl -s -o /dev/null -A "$XSS" -e "https://evil.example/?q=$XSS" --cacert "$WORK/pebble-root.pem" "https://$SITE/%22%3E%3Cimg%20src=x%20onerror=alert(3)%3E" || true
logger -t ci-hostile "$XSS"
printf 'To: xss@mail.example\nSubject: %s\n\nhi\n' "$XSS" | /usr/sbin/sendmail -i -- xss@mail.example
curl -sk -o /dev/null -X POST -H 'Content-Type: application/json' -H 'Origin: https://127.0.0.1:8443' \
	-d '{"email":"\"><img src=x onerror=alert(4)>@ci.example.com","password":"wrong-password-123"}' https://127.0.0.1:8443/api/v1/auth/login || true
mkdir -p "/home/$U1/public/wp-content/plugins/ci-hostile"
printf '<?php\n/*\nPlugin Name: %s\nVersion: 1.0\n*/\n' "$XSS" >"/home/$U1/public/wp-content/plugins/ci-hostile/ci-hostile.php"
chown -R "$U1:$U1" "/home/$U1/public/wp-content/plugins/ci-hostile"

log "every screen in a browser: each role, desktop and phone"
# A browser is a visitor, so it runs as the person who started the test rather than as root
# (Firefox will not start as root in another user's home); without sudo, it is whoever runs this.
VISITOR=${SUDO_USER:-root}
SCREENS=${SCREENS_DIR:-$WORK/screens}
VISIT=$(runuser -u "$VISITOR" -- mktemp -d)
"$WORK/apiclient" browser-accounts --state "$STATE" --domain "$SITE" --out "$VISIT/browser.json"
chown "$VISITOR" "$VISIT/browser.json"
mkdir -p "$SCREENS" && chown "$VISITOR" "$SCREENS"
visit() { runuser -u "$VISITOR" -- env "PATH=$PATH" "$@"; }
# BROWSERS: the engines to check every screen in; CI uses Chrome, Firefox and Safari's WebKit.
for b in ${BROWSERS:-chromium}; do
	visit BROWSER="$b" node test/browser/crawl.mjs "$VISIT/browser.json" "$SCREENS/$b"
	visit BROWSER="$b" node test/browser/signedout.mjs "$VISIT/browser.json" "$SCREENS/$b/signedout"
done
rm -rf "/home/$U1/public/$XSS.php" "/home/$U1/public/wp-content/plugins/ci-hostile"
if [ "${FORMS_TEST:-}" = true ]; then
	log "every form with empty, very long, Unicode and hostile values"
	visit node test/browser/forms.mjs "$VISIT/browser.json" "$SCREENS/forms"
fi
rm -rf "$VISIT"

log "real cron, sshd, MariaDB, Nginx and PHP-FPM against every combination, on a throwaway site"
"$WORK/apiclient" site-create --state "$STATE" --domain "real.ci-test.example"
# -p 1: the packages share one site user, and two of them rewrite its crontab.
SKPANEL_TEST_SITE=realcitestexample SKPANEL_TEST_SSHD=1 SKPANEL_TEST_MARIADB=1 SKPANEL_TEST_NGINX=1 \
	"$GO" test -count=1 -p 1 -v -run '^Test(Cron|SSH|DB|Schedule|Vhosts|Pools)Real$' ./internal/agent ./internal/cron ./internal/stack
"$WORK/apiclient" site-delete --state "$STATE" --domain "real.ci-test.example"

log "crashes and two changes at once: kill -9 the panel and the agent mid-job"
"$WORK/apiclient" crash --state "$STATE" --domain "$SITE"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "load: 30 more websites at once, panel speed and memory"
"$WORK/apiclient" load --state "$STATE"
MEM=$(systemctl show skpanel.service -p MemoryCurrent --value)
case "$MEM" in
'' | *[!0-9]*) echo "panel memory: not reported ($MEM)" ;;
*)
	echo "panel memory with all of the above done: $((MEM / 1048576)) MB"
	[ "$MEM" -lt $((200 * 1048576)) ] || fail "the panel uses $((MEM / 1048576)) MB of memory"
	;;
esac
for pool in /etc/php/*/fpm/pool.d/skp-load*; do
	[ ! -e "$pool" ] || fail "PHP pool of a deleted site left behind: $pool"
done
id s_load00citestexample 2>/dev/null && fail "system user of a deleted site was left behind"

log "the routes no other step calls: folder ZIP, cron preview, alert channels, support bundle, one-click fixes, two-step reset"
"$WORK/apiclient" more-routes --state "$STATE" --domain "$SITE"

log "signed update $V1 -> $V2"
publish $V2 "$T2"
expect_output "Update available: $V1 → $V2" /opt/skpanel/current/skpanel update check
/opt/skpanel/current/skpanel update apply
wait_healthy $V2
[ "$(current)" = $V2 ] || fail "current is $(current) after update"
ls /var/lib/skpanel/update/backups/state-$V1-*.db >/dev/null || fail "no pre-update database backup"
"$WORK/apiclient" check --state "$STATE" --want-version $V2
"$WORK/apiclient" repair-after-update --state "$STATE" --want-version $V2

log "broken release $VBAD must roll back by itself"
publish $VBAD "$TBAD"
if /opt/skpanel/current/skpanel update apply; then fail "broken update reported success"; fi
wait_healthy $V2
[ "$(current)" = $V2 ] || fail "current is $(current) after rollback"
python3 - <<PY || fail "status.json does not record the rollback"
import json; s = json.load(open("/var/lib/skpanel/update/status.json"))
assert s["state"] == "rolled_back", s["state"]
assert "$VBAD" in s.get("bad_versions", []), s
PY
"$WORK/apiclient" check --state "$STATE" --want-version $V2
expect_output "failed its health check" /opt/skpanel/current/skpanel update check

log "withdrawn version forces an upgrade even with auto-update off"
"$WORK/apiclient" policy --state "$STATE" --auto=false
publish $V3 "$T3" --revoke $V2
/opt/skpanel/current/skpanel update auto | tee "$WORK/auto.log"
grep -q "Required update" "$WORK/auto.log" || fail "forced update not detected"
wait_healthy $V3
"$WORK/apiclient" check --state "$STATE" --want-version $V3
"$WORK/apiclient" repair-after-update --state "$STATE" --want-version $V3

log "a release whose binary is not the signed version is refused"
publish 1.0.4 "$T3"
if /opt/skpanel/current/skpanel update apply 2>"$WORK/mismatch.err"; then fail "installed a binary that reports another version"; fi
grep -q "reports" "$WORK/mismatch.err" || fail "unexpected error: $(cat "$WORK/mismatch.err")"
[ "$(current)" = $V3 ] || fail "current changed to $(current)"

log "an artifact modified after signing is refused"
publish 1.0.5 "$T5"
for f in "$WORK"/repo/targets/releases/*.skpanel_1.0.5_linux_"$ARCH".tar.gz; do printf 'tampered' >>"$f"; done
if /opt/skpanel/current/skpanel update apply 2>"$WORK/tamper.err"; then fail "installed a tampered artifact"; fi
[ "$(current)" = $V3 ] || fail "current changed to $(current)"
wait_healthy $V3

log "sites survive panel updates"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"
"$WORK/apiclient" site-update --state "$STATE" --domain "$SITE" --aliases "alias.$SITE"
"$WORK/apiclient" apps-final --state "$STATE"

log "going back by hand: skpanel update rollback $V3 -> $V2"
expect_output "$V2" /opt/skpanel/current/skpanel update rollback
wait_healthy $V2
[ "$(current)" = $V2 ] || fail "current is $(current) after a manual rollback"
"$WORK/apiclient" check --state "$STATE" --want-version $V2
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"

log "website email and Git deploy survive panel updates and a rollback"
"$WORK/apiclient" mail-final --state "$STATE" --domain "$SITE"
"$WORK/apiclient" deploy-final --state "$STATE"

log "safety rails"
if /opt/skpanel/current/skpanel image-prep --yes 2>"$WORK/prep.err"; then fail "image-prep wiped a claimed server"; fi
grep -q "claimed by an owner" "$WORK/prep.err" || fail "image-prep refusal message: $(cat "$WORK/prep.err")"
NEWPW=$(/opt/skpanel/current/skpanel admin reset-password | sed -n 's/^New password for [^:]*: //p')
[ -n "$NEWPW" ] || fail "reset-password printed no password"
/opt/skpanel/current/skpanel doctor
/opt/skpanel/current/skpanel update status >/dev/null

log "support bundle: diagnostics with secrets removed"
/opt/skpanel/current/skpanel support-bundle --out "$WORK/support.tar.gz" >/dev/null
mkdir -p "$WORK/support" && tar -xzf "$WORK/support.tar.gz" -C "$WORK/support"
for f in README.txt doctor.json system/services.txt logs/panel.txt config/config.toml; do
	[ -s "$WORK/support/skpanel-support/$f" ] || fail "support bundle lacks $f"
done
grep -q '"name"' "$WORK/support/skpanel-support/doctor.json" || fail "support bundle has no health checks"
! grep -rqF -e "integration-test-owner-pass-42" -e "$ROOT_PASSWORD" -e "$NEWPW" -e "PRIVATE KEY-----" -e "ci mail:pass 1" "$WORK/support" || fail "a secret reached the support bundle"

log "uninstall: the panel goes, websites and their setup stay"
if /opt/skpanel/current/skpanel uninstall >"$WORK/uninstall.out" 2>&1; then fail "uninstall ran without --yes"; fi
grep -q "Backups page" "$WORK/uninstall.out" || fail "uninstall did not warn about backup passwords: $(cat "$WORK/uninstall.out")"
systemctl is-active --quiet skpanel || fail "uninstall without --yes stopped the panel"
APPS=$(systemctl list-units --state=active --no-legend 'skpanel-app-*' | wc -l)
/opt/skpanel/current/skpanel uninstall --yes
for p in /opt/skpanel /etc/skpanel /var/lib/skpanel /var/log/skpanel /run/skpanel /usr/local/bin/skpanel \
	/etc/systemd/system/skpanel.service /etc/systemd/system/skpanel-update.timer /etc/logrotate.d/skpanel \
	/etc/update-motd.d/90-skpanel /usr/local/lib/skpanel/phpmyadmin /var/lib/skpanel-pma; do
	[ ! -e "$p" ] || fail "uninstall left $p"
done
! id skpanel >/dev/null 2>&1 || fail "uninstall left the skpanel user"
! id skpanel-pma >/dev/null 2>&1 || fail "uninstall left phpMyAdmin's user"
[[ "$(ss -ltn)" != *":8443 "* ]] || fail "something still listens on the panel's port"
[[ "$(ufw show added)" != *" 8443/tcp"* ]] || fail "the panel's port is still open in the firewall: $(ufw show added)"
[ -z "$(mariadb -N -e "SELECT User FROM mysql.user WHERE User LIKE 'skppma%'")" ] || fail "uninstall left a phpMyAdmin login"
expect_output "CI shop" curl -fsS --cacert "$WORK/pebble-root.pem" "https://$SITE/"
[ "$(systemctl list-units --state=active --no-legend 'skpanel-app-*' | wc -l)" = "$APPS" ] || fail "apps stopped with the panel"
fail2ban-client status sshd >/dev/null || fail "Fail2ban lost its SSH jail"
! fail2ban-client status skpanel >/dev/null 2>&1 || fail "Fail2ban still watches the panel's sign-in log"
[ -e /var/backups/skpanel-ci/config ] || fail "uninstall removed the backups"
nginx -t 2>/dev/null || fail "Nginx's configuration broke without the panel"
sshd -t || fail "SSH's configuration broke without the panel"

log "all integration checks passed on $(os_name)"
