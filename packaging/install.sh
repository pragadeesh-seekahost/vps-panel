#!/usr/bin/env bash
# skpanel installer.
#
# Run from an extracted release directory (skpanel_<version>_linux_<arch>/):
#   sudo ./install.sh
#
# Phase 0 installs from the local directory only. Downloading and verifying
# a signed release from the update server arrives with the updater (Phase 1).
set -euo pipefail

PANEL_USER=skpanel
PREFIX=/opt/skpanel
ETC=/etc/skpanel
DATA=/var/lib/skpanel
LOGS=/var/log/skpanel
PORT=8443

SRC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
FORCE=0

usage() {
	echo "usage: $0 [--force]"
	echo "  --force   install on a system the panel does not support"
}

die() { echo "install: $*" >&2; exit 1; }
log() { echo "==> $*"; }

while [ $# -gt 0 ]; do
	case "$1" in
	--force) FORCE=1 ;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; exit 2 ;;
	esac
	shift
done

[ "$(id -u)" -eq 0 ] || die "must run as root"
[ -x "$SRC_DIR/skpanel" ] || die "skpanel binary not found next to install.sh"
command -v systemctl >/dev/null || die "systemd is required"

# --- OS check -----------------------------------------------------------
# shellcheck disable=SC1091
# The panel binary knows which systems it supports (package platform);
# asking it keeps that list in one place.
if PLATFORM=$("$SRC_DIR/skpanel" platform 2>&1); then
	log "system: $PLATFORM"
else
	[ "$FORCE" -eq 1 ] || die "${PLATFORM#skpanel: } (use --force to install anyway; only sign-in, logs and updates will work)"
	log "WARNING: ${PLATFORM#skpanel: }; installing anyway (--force)"
fi

VERSION=$("$SRC_DIR/skpanel" version | awk '{print $2}')
[ -n "$VERSION" ] || die "could not read binary version"
case "$VERSION" in
*/* | *..* | '') die "refusing suspicious version string '$VERSION'" ;;
esac
log "installing skpanel $VERSION"

# A server set up by a 0.9 test release keeps it: 1.0 starts from a new
# database and does not take those over.
"$SRC_DIR/skpanel" db check "$DATA/state.db" || die "$DATA/state.db cannot be upgraded; nothing was changed"

# --- user and directories -----------------------------------------------
if ! id "$PANEL_USER" >/dev/null 2>&1; then
	log "creating system user $PANEL_USER"
	useradd --system --user-group --home-dir "$DATA" --no-create-home --shell /usr/sbin/nologin "$PANEL_USER"
fi

install -d -m 0755 -o root -g root "$PREFIX" "$PREFIX/releases"
install -d -m 0750 -o root -g "$PANEL_USER" "$ETC"
install -d -m 0700 -o "$PANEL_USER" -g "$PANEL_USER" "$ETC/tls"
install -d -m 0755 -o root -g root "$ETC/update"
install -d -m 0750 -o "$PANEL_USER" -g "$PANEL_USER" "$DATA" "$LOGS"

if [ ! -e "$ETC/config.toml" ]; then
	log "writing default $ETC/config.toml"
	install -m 0640 -o root -g "$PANEL_USER" /dev/stdin "$ETC/config.toml" <<CONF
# skpanel configuration. Restart skpanel and skpanel-agent after changes.
listen       = ":$PORT"
claim_with_root_password = true
data_dir     = "$DATA"
log_dir      = "$LOGS"
tls_dir      = "$ETC/tls"
agent_socket = "/run/skpanel/agent.sock"
panel_user   = "$PANEL_USER"
log_level    = "info"

[update]
metadata_url = "${SKPANEL_UPDATE_URL:-https://updates.seekahost.com/skpanel}/metadata"
targets_url  = "${SKPANEL_UPDATE_URL:-https://updates.seekahost.com/skpanel}/targets"
CONF
fi

# --- update trust anchor ------------------------------------------------
# The trusted TUF root ships with the release; after the first install the
# updater follows signed root rotations itself, so an existing file is kept.
if [ -f "$SRC_DIR/update/root.json" ] && [ ! -e "$ETC/update/root.json" ]; then
	install -m 0644 "$SRC_DIR/update/root.json" "$ETC/update/root.json"
fi

# --- release + atomic switch --------------------------------------------
REL="$PREFIX/releases/$VERSION"
install -d -m 0755 "$REL"
install -m 0755 "$SRC_DIR/skpanel" "$REL/skpanel.new"
mv -f "$REL/skpanel.new" "$REL/skpanel"
ln -sfn "$REL" "$PREFIX/current.new"
mv -T -f "$PREFIX/current.new" "$PREFIX/current"

# `skpanel` on the PATH for the recovery commands (always the current release).
ln -sfn "$PREFIX/current/skpanel" /usr/local/bin/skpanel

# Keep the three newest releases.
find "$PREFIX/releases" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' |
	sort -rn | awk 'NR>3 {print $2}' | while read -r old; do
	[ "$(readlink -f "$PREFIX/current")" = "$old" ] || rm -rf -- "$old"
done

# --- systemd ------------------------------------------------------------
for unit in "$SRC_DIR"/systemd/*; do
	install -m 0644 "$unit" "/etc/systemd/system/$(basename "$unit")"
done
if [ -d /etc/update-motd.d ]; then
	install -m 0755 "$SRC_DIR/motd/90-skpanel" /etc/update-motd.d/90-skpanel
fi
systemctl daemon-reload
systemctl enable skpanel-agent.service skpanel.service >/dev/null
systemctl restart skpanel-agent.service
systemctl restart skpanel.service
if [ -f "$ETC/update/root.json" ]; then
	systemctl enable --now skpanel-update.timer >/dev/null 2>&1
else
	log "no update trust root in this build: automatic updates stay off"
fi

# --- firewall -----------------------------------------------------------
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active"; then
	log "opening port $PORT/tcp in ufw"
	ufw allow "$PORT/tcp" comment "skpanel" >/dev/null
fi

# --- health check -------------------------------------------------------
log "waiting for the panel to become healthy"
for _ in $(seq 1 30); do
	if curl -fsk --max-time 2 "https://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
		IP=$(hostname -I 2>/dev/null | awk '{print $1}')
		FP=$(openssl x509 -in "$ETC/tls/panel.crt" -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)
		echo
		echo "skpanel $VERSION is running:  https://${IP:-<server-ip>}:$PORT"
		echo "Certificate SHA-256 fingerprint: ${FP:-unknown}"
		echo
		"$PREFIX/current/skpanel" claim-token || true
		exit 0
	fi
	sleep 1
done
journalctl -u skpanel -u skpanel-agent -n 30 --no-pager >&2 || true
die "panel did not become healthy within 30s"
