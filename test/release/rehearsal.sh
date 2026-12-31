#!/usr/bin/env bash
# shellcheck disable=SC2016 # single-quoted commands are expanded inside the VM
# usage: test/release/rehearsal.sh <apiclient binary>
# A release rehearsal: docs/runbooks/update-server.md step by step with its real commands, from the
# key ceremony to a withdrawn release and the yearly root renewal. The update server is served from
# this machine at its real address, https://updates.seekahost.com/skpanel, and customers' servers
# follow it: one installed with the one-line command on Ubuntu 22.04, one from the OS image on
# 24.04 and one on the beta channel on 26.04. Run from the repository root as root, on a host with
# KVM, QEMU, Packer, Go and Node.js.
set -euo pipefail

CLIENT=$(realpath "$1")
WORK=$(mktemp -d)
CACHE=${VM_CACHE:-$HOME/.cache/skpanel-vm}
ROOT_PASSWORD="rh-Root-$(head -c 9 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"
REPO=$WORK/update-repo
WWW=$WORK/www
IMAGE=output/skpanel-ubuntu-24.04/skpanel-ubuntu-24.04.qcow2

# shellcheck source=test/integration/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../integration/lib.sh"
# shellcheck source=test/vm/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../vm/lib.sh"

on_exit() {
	status=$?
	stop_servers "$status"
	if [ "$status" -ne 0 ]; then tail -n 30 "$WORK/updates.seekahost.com.log" 2>/dev/null || true; fi
	if [ -n "${HTTPS_PID:-}" ]; then kill "$HTTPS_PID" 2>/dev/null || true; fi
	rm -rf "$WORK"
	exit "$status"
}
trap on_exit EXIT

[ "$(id -u)" -eq 0 ] || fail "run as root"

# build makes the release tarballs for version v with `make dist` and keeps them.
build() {
	local v=$1
	make dist VERSION="$v" UPDATE_ROOT="$REPO/metadata/1.root.json" >"$WORK/dist-$v.log" 2>&1 || fail "make dist $v: $(tail -n 30 "$WORK/dist-$v.log")"
	mkdir -p "$WORK/dist-$v" && mv dist/* "$WORK/dist-$v/"
	(cd "$WORK/dist-$v" && sha256sum --quiet -c SHA256SUMS) || fail "SHA256SUMS does not match the $v tarballs"
}

# publish signs version v into channel with the release pipeline's keys only.
publish() {
	local channel=$1 v=$2
	shift 2
	bin/skpanel-release publish --repo "$REPO" --keys "$WORK/pipeline" --channel "$channel" --version "$v" \
		--artifact "amd64=$WORK/dist-$v/skpanel_${v}_linux_amd64.tar.gz" \
		--artifact "arm64=$WORK/dist-$v/skpanel_${v}_linux_arm64.tar.gz" "$@"
}

# upload copies the repository to the static host in the order the runbook gives: what a new
# timestamp points at is in place before the timestamp, then the install script and the download
# page's description of the release.
upload() {
	mkdir -p "$WWW/skpanel/targets" "$WWW/skpanel/metadata"
	cp -a "$REPO/targets/." "$WWW/skpanel/targets/"
	find "$REPO/metadata" -name '*.*.json' -exec cp {} "$WWW/skpanel/metadata/" \;
	cp "$REPO/metadata/timestamp.json" "$WWW/skpanel/metadata/"
	if [ -f "$REPO/install.sh" ]; then cp "$REPO/install.sh" "$REPO/latest.json" "$WWW/skpanel/"; fi
}

version_on() { on "$1" 'basename "$(readlink /opt/skpanel/current)"'; }

# hourly_check runs each server's hourly update job now and checks the version each ends on.
hourly_check() {
	local n want
	for pair in "$@"; do
		n=${pair%=*} want=${pair#*=}
		on "$n" 'systemctl start skpanel-update.service' || fail "server $n: the update job failed: $(on "$n" 'journalctl -u skpanel-update --no-pager -n 20')"
		[ "$(version_on "$n")" = "$want" ] || fail "server $n runs $(version_on "$n"), want $want"
	done
}

client() {
	local n=$1
	shift
	on "$n" "/root/apiclient $* --state /root/st.json"
}

# A server's cloud-init trusts the rehearsal's certificate for updates.seekahost.com and reaches
# it on this machine (10.0.2.2 from inside a QEMU VM).
updates_access() {
	printf 'ca_certs:\n  trusted:\n    - |\n'
	sed 's/^/      /' "$WORK/updates.seekahost.com.crt"
	printf 'bootcmd:\n  - grep -q updates.seekahost.com /etc/hosts || echo "10.0.2.2 updates.seekahost.com" >>/etc/hosts\n'
}

# customer boots server n from base, waits for it, claims it and sets its update policy.
customer() {
	local n=$1 base=$2 channel=$3
	boot "$n" "$base" "$(updates_access)"
	wait_ssh "$n"
	on "$n" 'cloud-init status --wait >/dev/null || true'
	copy_to "$n" "$CLIENT" /root/apiclient
	if [ "$n" != img ]; then on "$n" "$INSTALL" >"$WORK/$n.install.log" 2>&1 || fail "server $n: the one-line install failed: $(tail -n 30 "$WORK/$n.install.log")"; fi
	wait_panel "$n"
	[ "$(version_on "$n")" = 1.0.0 ] || fail "server $n runs $(version_on "$n") after install"
	client "$n" claim --root-password "'$ROOT_PASSWORD'" >/dev/null
	client "$n" policy --auto=true --channel "$channel"
}

log "key ceremony: the release tool and the four signing keys; root's goes offline"
make release-tool >/dev/null
bin/skpanel-release init --repo "$REPO" --keys "$WORK/ceremony"
mkdir -m 700 "$WORK/offline" "$WORK/pipeline"
mv "$WORK/ceremony/root.key" "$WORK/offline/"
mv "$WORK/ceremony/"*.key "$WORK/pipeline/"

log "release 1.0.0: make dist, published to beta and promoted to stable"
build 1.0.0
for arch in amd64 arm64; do
	tar -xzOf "$WORK/dist-1.0.0/skpanel_1.0.0_linux_$arch.tar.gz" "skpanel_1.0.0_linux_$arch/update/root.json" | cmp -s - "$REPO/metadata/1.root.json" ||
		fail "the $arch tarball does not carry the ceremony's root.json"
done
tar -xzf "$WORK/dist-1.0.0/skpanel_1.0.0_linux_arm64.tar.gz" -C "$WORK" skpanel_1.0.0_linux_arm64/skpanel
[[ "$(file -b "$WORK/skpanel_1.0.0_linux_arm64/skpanel")" == *"ARM aarch64"* ]] || fail "the arm64 tarball's program is not for arm64"
publish beta 1.0.0 >/dev/null
INSTALL=$(publish stable 1.0.0 | sed -n 's/^Install command: //p')
[ "$INSTALL" = "curl -fsSL https://updates.seekahost.com/skpanel/install.sh | sudo bash" ] || fail "install command: $INSTALL"
upload
serve_https updates.seekahost.com 443 "$WWW"

log "the OS image, built from the 1.0.0 release"
rm -rf output/skpanel-ubuntu-24.04
packer build -var ubuntu=24.04 -var panel_tarball="$WORK/dist-1.0.0/skpanel_1.0.0_linux_amd64.tar.gz" image/ >"$WORK/packer.log" 2>&1 ||
	fail "packer: $(tail -n 40 "$WORK/packer.log")"

log "three customers: the one-line command on 22.04, the image on 24.04, beta on 26.04"
customer one "$(cloud_image jammy)" stable
customer img "$IMAGE" stable
customer beta "$(cloud_image resolute)" beta

log "1.0.1 on beta: only the beta server takes it"
build 1.0.1
publish beta 1.0.1 >/dev/null
upload
hourly_check beta=1.0.1 one=1.0.0 img=1.0.0

log "1.0.1 promoted to stable: every server takes it, and the install command now gives 1.0.1"
publish stable 1.0.1 >/dev/null
upload
hourly_check one=1.0.1 img=1.0.1 beta=1.0.1
for n in one img beta; do client "$n" login >/dev/null; done
[[ "$(curl -fsS https://updates.seekahost.com/skpanel/install.sh)" == *"skpanel_1.0.1_linux_amd64"* ]] || fail "install.sh does not give 1.0.1"
# The download page's links fetch exactly the release's tarballs.
curl -fsS -o "$WORK/latest.json" https://updates.seekahost.com/skpanel/latest.json
python3 - "$WORK/latest.json" "$WORK/dist-1.0.1/SHA256SUMS" <<'PY' || fail "latest.json does not describe 1.0.1: $(cat "$WORK/latest.json")"
import hashlib, json, sys, urllib.request
latest = json.load(open(sys.argv[1]))
sums = {line.split()[1]: line.split()[0] for line in open(sys.argv[2])}
assert latest["version"] == "1.0.1", latest["version"]
assert latest["install_command"] == "curl -fsSL https://updates.seekahost.com/skpanel/install.sh | sudo bash"
assert sorted(d["arch"] for d in latest["downloads"]) == ["amd64", "arm64"]
for d in latest["downloads"]:
    data = urllib.request.urlopen(d["url"]).read()
    want = sums["skpanel_1.0.1_linux_%s.tar.gz" % d["arch"]]
    assert hashlib.sha256(data).hexdigest() == d["sha256"] == want and len(data) == d["size"], d
PY

log "the daily job, with the release pipeline's keys"
bin/skpanel-release refresh --repo "$REPO" --keys "$WORK/pipeline"
upload
for n in one img beta; do on "$n" '/opt/skpanel/current/skpanel update check' >/dev/null || fail "server $n: check after the daily job"; done

log "withdrawing 1.0.1 on both channels: servers move to 1.0.2 with automatic updates off"
for n in one img beta; do client "$n" policy --auto=false --channel "$([ "$n" = beta ] && echo beta || echo stable)" >/dev/null; done
build 1.0.2
publish beta 1.0.2 --revoke 1.0.1 >/dev/null
publish stable 1.0.2 --revoke 1.0.1 >/dev/null
upload
hourly_check one=1.0.2 img=1.0.2 beta=1.0.2

log "the yearly root renewal on the offline machine, replacing the timestamp key"
bin/skpanel-release renew-root --repo "$REPO" --keys "$WORK/offline" --rotate timestamp
mv "$WORK/offline/timestamp.key" "$WORK/pipeline/timestamp.key"
bin/skpanel-release refresh --repo "$REPO" --keys "$WORK/pipeline"
upload
for n in one img beta; do
	on "$n" '/opt/skpanel/current/skpanel update check' >/dev/null || fail "server $n: check after the root renewal"
	[ "$(on "$n" 'python3 -c "import json; print(json.load(open(\"/var/lib/skpanel/update/metadata/root.json\"))[\"signed\"][\"version\"])"')" = 2 ] ||
		fail "server $n does not trust the renewed root"
done

log "a server made from the old image after the renewal still finds 1.0.2"
boot late "$IMAGE" "$(updates_access)"
wait_ssh late
on late 'cloud-init status --wait >/dev/null || true'
wait_panel late
LATE=$(on late '/opt/skpanel/current/skpanel update check' 2>&1) || fail "a new server from the image: $LATE"
[[ "$LATE" == *"Update available: 1.0.0 → 1.0.2"* ]] || fail "a new server from the image: $LATE"

log "the release rehearsal passed"
