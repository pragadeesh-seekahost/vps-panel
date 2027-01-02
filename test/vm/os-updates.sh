#!/usr/bin/env bash
# shellcheck disable=SC2016 # single-quoted commands are expanded inside the VM
# usage: test/vm/os-updates.sh <jammy|noble|resolute> <panel tarball> <apiclient binary>
# Ubuntu updates from the panel on a real VM that starts from Ubuntu's first release image, so
# hundreds of updates wait: Install updates with GRUB's saved boot disk gone and an install cut
# off earlier, the agent restarted in the middle, a reboot into the new kernel, an update that
# stops at a question finished in the update terminal, and the refusals for a full disk and /boot.
set -euo pipefail

CODENAME=$1
TARBALL=$(realpath "$2")
CLIENT=$(realpath "$3")
WORK=$(mktemp -d)
CACHE=${VM_CACHE:-$HOME/.cache/skpanel-vm}
ROOT_PASSWORD="vm-Root-$(head -c 9 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"
DOMAIN=shop.vm-test.example

# shellcheck source=test/integration/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../integration/lib.sh"
# shellcheck source=test/vm/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

on_exit() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "---- updates: dpkg, GRUB and apt's log ----"
		on u 'dpkg --audit; debconf-show grub-pc; grub-probe --target=disk /boot; ls -l /dev/disk/by-id; tail -n 60 /var/log/apt/term.log' 2>/dev/null || true
	fi
	stop_servers "$status"
	rm -rf "$WORK"
	exit "$status"
}
trap on_exit EXIT

# first_image prints Ubuntu's first cloud image of the release, downloaded once into CACHE.
first_image() {
	local dir ver img
	case $1 in
	jammy) dir=release-20220420 ver=22.04 ;;
	noble) dir=release-20240423 ver=24.04 ;;
	resolute) dir=release-20260421 ver=26.04 ;;
	*) fail "unknown Ubuntu $1" ;;
	esac
	img="$CACHE/$1-$dir.img"
	mkdir -p "$CACHE"
	if [ ! -s "$img" ]; then
		curl -fsSL --retry 3 -o "$img.part" "https://cloud-images.ubuntu.com/releases/$1/$dir/ubuntu-$ver-server-cloudimg-amd64.img"
		mv "$img.part" "$img"
	fi
	echo "$img"
}

client() {
	local cmd=$1
	shift
	on u "/root/apiclient $cmd --state /root/st.json --domain $DOMAIN $*"
}

# The panel's own dist-upgrade, not the dry runs that count waiting updates; the brackets keep the
# pattern from matching the shell that runs pgrep.
UPGRADING='[D]Pkg::Lock::Timeout=600 .*dist-upgrade'

status_of() { on u "dpkg-query -W -f='\${db:Status-Abbrev}' $1" | tr -d ' '; }

# make_packages builds the test's own packages on the server: one whose install is cut off, and
# one whose new version asks a question at critical priority, as GRUB does, and fails unanswered.
make_packages() {
	on u bash -s <<'EOS'
set -e
pkg() {
	local name=$1 ver=$2 d=/root/pkgs/$1-$2
	mkdir -p "$d/DEBIAN"
	printf 'Package: %s\nVersion: %s\nArchitecture: all\nMaintainer: test <test@example.com>\nDescription: skpanel test package\n' "$name" "$ver" >"$d/DEBIAN/control"
}
pkg skpanel-test-cut 1
pkg skpanel-test-ask 1
pkg skpanel-test-ask 2
d=/root/pkgs/skpanel-test-ask-2/DEBIAN
printf 'Template: skpanel-test-ask/disk\nType: string\nDescription: SKTEST_DISK\n SKTEST_DISK: which disk should the test package use?\n' >"$d/templates"
printf '#!/bin/sh\nset -e\n. /usr/share/debconf/confmodule\ndb_input critical skpanel-test-ask/disk || true\ndb_go || true\n' >"$d/config"
printf '#!/bin/sh\nset -e\n. /usr/share/debconf/confmodule\ndb_get skpanel-test-ask/disk\n[ -n "$RET" ] || { echo "no disk chosen" >&2; exit 1; }\necho "$RET" >/root/sktest-answer\n' >"$d/postinst"
chmod 755 "$d/config" "$d/postinst"
for p in /root/pkgs/*/; do dpkg-deb -b --root-owner-group "$p" "${p%/}.deb" >/dev/null; done
mkdir -p /srv/skpanel-test-repo
EOS
}

log "Ubuntu $CODENAME as first released, with every update since waiting"
# Ubuntu's own daily updates are off so what installs, and when, is the panel's doing.
boot u "$(first_image "$CODENAME")" 'bootcmd:
  - [systemctl, mask, --now, apt-daily.timer, apt-daily-upgrade.timer]'
wait_ssh u
on u 'cloud-init status --wait >/dev/null || true; . /etc/os-release; echo "$PRETTY_NAME, kernel $(uname -r)"'
# cloud-init before 22.2, on the first 22.04 image, does not read the chpasswd users list.
on u "echo 'root:$ROOT_PASSWORD' | chpasswd"
KERNEL=$(on u 'uname -r')
copy_to u "$TARBALL" /root/
copy_to u "$CLIENT" /root/apiclient
on u "cd /root && tar -xzf $(basename "$TARBALL") && ./$(basename "$TARBALL" .tar.gz)/install.sh" || fail "install.sh failed"
on u "echo '127.0.0.1 $DOMAIN py.$DOMAIN node.$DOMAIN' >> /etc/hosts"
client claim --root-password "'$ROOT_PASSWORD'" || fail "claim"
client vm-setup || fail "setting the server up"
WAITING=$(on u 'apt-get -qq update && apt-get -s dist-upgrade | grep -c "^Inst "')
echo "$WAITING updates waiting"
[ "$WAITING" -ge 100 ] || fail "only $WAITING updates wait on the first release image"

log "1. GRUB's saved boot disk is gone, as on a VPS made from a template, then GRUB updates"
on u 'dpkg-query -W -f="\${db:Status-Abbrev}" grub-pc | grep -q "^ii" && test -e /boot/grub/i386-pc/core.img' ||
	fail "the image boots without grub-pc, so the test cannot break it"
on u 'printf "grub-pc grub-pc/install_devices multiselect /dev/disk/by-id/ata-GONE\ngrub-pc grub-pc/cloud_style_installation boolean false\n" | debconf-set-selections'
# 22.04's GRUB checks the saved disk only when reconfigured, never on an update; later releases
# check it on every update and stop there without a person.
if [ "$CODENAME" = jammy ]; then
	on u 'DEBIAN_FRONTEND=noninteractive apt-get install -y -q --reinstall grub-pc >/root/grub.log 2>&1' ||
		fail "22.04's GRUB update checked the saved disk: $(on u 'tail -n 20 /root/grub.log')"
	echo "22.04's GRUB update does not check the saved disk; it stays wrong until GRUB is reconfigured"
else
	if on u 'DEBIAN_FRONTEND=noninteractive apt-get install -y -q --reinstall grub-pc >/root/grub.log 2>&1'; then
		fail "GRUB installed on a disk that does not exist"
	fi
	[ "$(status_of grub-pc)" = iF ] || fail "grub-pc is $(status_of grub-pc) after its failed update, not half set up"
	echo "GRUB's update stops without a person, as on the owner's server: grub-pc is left half set up"
fi

log "2. an install was cut off earlier, and the owner changed the SSH settings file"
make_packages
on u 'dpkg --unpack /root/pkgs/skpanel-test-cut-1.deb >/dev/null'
[ "$(status_of skpanel-test-cut)" = iU ] || fail "the cut-off package is $(status_of skpanel-test-cut)"
on u 'echo "# skpanel-test: the owner changed this file" >> /etc/ssh/sshd_config'

log "3. Install updates, with the agent restarted while the packages install"
client os-updates >"$WORK/first.log" 2>&1 &
FIRST=$!
for _ in $(seq 1 600); do on u "pgrep -f '$UPGRADING' >/dev/null" && break; sleep 3; done
on u "pgrep -f '$UPGRADING' >/dev/null" || fail "the update never started: $(cat "$WORK/first.log")"
sleep 20
on u 'systemctl restart skpanel-agent'
on u "pgrep -f '$UPGRADING' >/dev/null" || fail "restarting the agent stopped the update"
echo "the update goes on after the agent restarted"
wait "$FIRST" || true
sed 's/^/  first try: /' "$WORK/first.log"
for _ in $(seq 1 900); do on u "! pgrep -f '$UPGRADING' >/dev/null" && break; sleep 3; done
client os-updates || fail "Install updates after the agent restart"
for p in grub-pc skpanel-test-cut; do [ "$(status_of $p)" = ii ] || fail "$p is $(status_of $p) after Install updates"; done
[ -z "$(on u 'dpkg --audit')" ] || fail "dpkg reports unfinished packages: $(on u 'dpkg --audit')"
on u 'grep -q "^# skpanel-test: the owner changed this file" /etc/ssh/sshd_config && sshd -t' || fail "the owner's SSH settings were replaced"
on u 'disk=$(grub-probe --target=disk /boot); saved=$(debconf-show grub-pc | sed -n "s/^[ *]*grub-pc\/install_devices: //p");
	echo "GRUB boots from $disk, saved as $saved"; [ "$(readlink -f "$saved")" = "$disk" ]' || fail "GRUB's boot disk is not the server's disk"
on u 'DEBIAN_FRONTEND=noninteractive dpkg-reconfigure grub-pc >/dev/null 2>&1' || fail "GRUB still cannot install without a person"

log "4. the restart the updates ask for"
on u 'test -f /var/run/reboot-required' || fail "no restart asked for after $WAITING updates"
on u 'systemctl reboot' || true
sleep 10
wait_ssh u
wait_panel u
[ "$(on u 'uname -r')" != "$KERNEL" ] || fail "the server still runs kernel $KERNEL"
echo "kernel $KERNEL -> $(on u 'uname -r')"
client vm-verify || fail "the websites after the updates and the reboot"

log "5. an update that stops at a question, finished in the update terminal"
on u 'dpkg -i /root/pkgs/skpanel-test-ask-1.deb >/dev/null && cp /root/pkgs/skpanel-test-ask-2.deb /srv/skpanel-test-repo/ &&
	cd /srv/skpanel-test-repo && { dpkg-deb -f skpanel-test-ask-2.deb; echo "Filename: ./skpanel-test-ask-2.deb";
		echo "Size: $(stat -c %s skpanel-test-ask-2.deb)"; echo "SHA256: $(sha256sum skpanel-test-ask-2.deb | cut -d" " -f1)"; echo; } >Packages &&
	echo "deb [trusted=yes] file:/srv/skpanel-test-repo ./" >/etc/apt/sources.list.d/skpanel-test.list'
client os-updates-stuck --package skpanel-test-ask || fail "the stuck update"
[ "$(status_of skpanel-test-ask)" = iF ] || fail "skpanel-test-ask is $(status_of skpanel-test-ask)"
client update-terminal --question SKTEST_DISK --answer /dev/vda || fail "finishing the update in the terminal"
[ "$(on u 'cat /root/sktest-answer')" = /dev/vda ] || fail "the package did not get the answer"
[ "$(status_of skpanel-test-ask)" = ii ] || fail "skpanel-test-ask is $(status_of skpanel-test-ask) after the terminal"
[ -z "$(on u 'dpkg --audit')" ] || fail "dpkg reports unfinished packages: $(on u 'dpkg --audit')"

log "6. no room: a full disk, then a full /boot"
on u 'fallocate -l $(($(df --output=avail -B1 / | tail -n 1) - (1200 << 20))) /fill; df -h / | tail -n 1'
client os-updates-refused --error "'not enough disk space to install the updates'" || fail "a full disk"
on u 'rm /fill'
on u 'cp -a /boot /root/boot-copy && mount -t tmpfs -o size=$(($(du -sm /boot | cut -f1) + 100))m tmpfs /boot &&
	cp -a /root/boot-copy/. /boot/ && df -h /boot | tail -n 1'
client os-updates-refused --error "'the boot area (/boot) has only'" || fail "a full /boot"
on u 'umount /boot && rm -rf /root/boot-copy'
client vm-verify || fail "the websites at the end"

log "the Ubuntu update checks passed on $CODENAME"
