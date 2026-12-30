#!/usr/bin/env bash
# shellcheck disable=SC2016 # single-quoted commands are expanded inside the VM
# usage: test/vm/image.sh <22.04|24.04|26.04> <panel tarball with update/root.json> <apiclient binary>
# Builds the OS image as image/README.md does, then boots two servers from it the way Virtualizor
# provisions a VPS (cloud-init sets root's password and SSH key), and checks each comes up as its
# own unclaimed server. Run from the repository root on a host with KVM, Packer and QEMU.
set -euo pipefail

UBUNTU=$1
TARBALL=$(realpath "$2")
CLIENT=$(realpath "$3")
WORK=$(mktemp -d)
IMAGE="output/skpanel-ubuntu-$UBUNTU/skpanel-ubuntu-$UBUNTU.qcow2"
ROOT_PASSWORD="img-Root-$(head -c 9 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"

# shellcheck source=test/integration/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../integration/lib.sh"

on_exit() {
	status=$?
	for n in a b; do
		if [ "$status" -ne 0 ] && [ -f "$WORK/$n.serial" ]; then
			echo "---- server $n console (last lines) ----"
			tail -n 60 "$WORK/$n.serial" || true
			on "$n" 'journalctl -b --no-pager -n 80 -u skpanel-firstboot -u skpanel -u skpanel-agent -u cloud-init' 2>/dev/null || true
		fi
		if [ -f "$WORK/$n.pid" ]; then kill "$(cat "$WORK/$n.pid")" 2>/dev/null || true; fi
	done
	rm -rf "$WORK"
	exit "$status"
}
trap on_exit EXIT

port() { case $1 in a) echo 2231 ;; b) echo 2232 ;; esac; }

on() {
	local n=$1
	shift
	ssh -i "$WORK/key" -p "$(port "$n")" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o ConnectTimeout=5 -o ServerAliveInterval=10 -o LogLevel=ERROR root@127.0.0.1 "$@"
}

wait_ssh() {
	local end=$((SECONDS + 600))
	until on "$1" true 2>/dev/null; do
		[ $SECONDS -lt $end ] || fail "server $1 did not come up over SSH in 10 minutes"
		sleep 3
	done
}

# boot starts a server from the image on a disk of the plan's size, with the order's root password
# and SSH key, as Virtualizor does.
boot() {
	local n=$1
	qemu-img create -q -f qcow2 -b "$(realpath "$IMAGE")" -F qcow2 "$WORK/$n.qcow2" 25G
	cat >"$WORK/$n.user-data" <<EOF
#cloud-config
disable_root: false
ssh_pwauth: false
users:
  - name: root
    ssh_authorized_keys: ["$(cat "$WORK/key.pub")"]
chpasswd:
  expire: false
  users:
    - {name: root, password: "$ROOT_PASSWORD", type: text}
EOF
	printf 'instance-id: vps-%s\nlocal-hostname: vps-%s\n' "$n" "$n" >"$WORK/$n.meta-data"
	cloud-localds "$WORK/$n.seed.iso" "$WORK/$n.user-data" "$WORK/$n.meta-data"
	qemu-system-x86_64 -machine accel=kvm -cpu host -smp 2 -m 2048 \
		-drive "file=$WORK/$n.qcow2,if=virtio" -drive "file=$WORK/$n.seed.iso,if=virtio,format=raw" \
		-nic "user,model=virtio,hostfwd=tcp:127.0.0.1:$(port "$n")-:22" \
		-display none -serial "file:$WORK/$n.serial" -daemonize -pidfile "$WORK/$n.pid"
}

# identity prints what must differ between any two servers built from the image and stay the same
# on each: its machine id, SSH host key and panel certificate.
identity() {
	on "$1" 'cat /etc/machine-id; cut -d" " -f2 /etc/ssh/ssh_host_ed25519_key.pub;
		openssl x509 -in /etc/skpanel/tls/panel.crt -noout -fingerprint -sha256'
}

# first_boot checks a server built from the image came up ready for its owner to claim.
first_boot() {
	local n=$1
	on "$n" 'cloud-init status --wait >/dev/null || true'
	for _ in $(seq 1 60); do on "$n" 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && break; sleep 2; done
	on "$n" 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' || fail "server $n: the panel does not answer"
	on "$n" 'systemctl is-active --quiet skpanel-firstboot && test -f /var/lib/skpanel/.initialized' ||
		fail "server $n: first-boot setup did not run"
	on "$n" 'test "$(wc -c </etc/machine-id)" -eq 33' || fail "server $n has no machine id"
	on "$n" 'swapon --show=NAME,SIZE --noheadings | grep -q "^/swapfile *2G"' ||
		fail "server $n: no 2 GB swap file on a 25 GB disk: $(on "$n" 'swapon --show; df -h /')"
	on "$n" '! id packer 2>/dev/null && test ! -e /tmp/skpanel' || fail "server $n still has the image build's user or files"
	on "$n" 'systemctl is-enabled --quiet skpanel-update.timer && test -s /etc/skpanel/update/root.json' ||
		fail "server $n does not take updates"
	on "$n" 'sh /etc/update-motd.d/90-skpanel' | grep -F "Claim code:" >/dev/null || fail "server $n: the login message shows no claim code"
	on "$n" '/opt/skpanel/current/skpanel doctor' || fail "server $n: doctor reports failures"
	scp -q -i "$WORK/key" -P "$(port "$n")" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
		"$CLIENT" root@127.0.0.1:/root/apiclient
}

log "building the Ubuntu $UBUNTU image with the panel pre-installed"
rm -rf "output/skpanel-ubuntu-$UBUNTU"
packer build -var ubuntu="$UBUNTU" -var panel_tarball="$TARBALL" image/
[ -s "$IMAGE" ] || fail "Packer made no image"
ls -lh "$IMAGE"

log "booting two servers from the image, as Virtualizor provisions a VPS"
ssh-keygen -q -t ed25519 -N '' -f "$WORK/key"
boot a
boot b
wait_ssh a
wait_ssh b
first_boot a
first_boot b
ID_A=$(identity a)
CODE=$(on a 'cat /var/lib/skpanel/claim-token')
SHARED=$(comm -12 <(printf '%s\n%s\n' "$ID_A" "$CODE" | sort) <({ identity b && on b 'cat /var/lib/skpanel/claim-token'; } | sort))
[ -z "$SHARED" ] || fail "two servers from one image share: $SHARED"
echo "each server has its own machine id, SSH host key, panel certificate and claim code"

log "the owner claims each server: one with the code from the login message, one with root's password"
on a "/root/apiclient claim --state /root/st.json --code '$CODE'" || fail "claim with the code"
on b "/root/apiclient claim --state /root/st.json --root-password '$ROOT_PASSWORD'" || fail "claim with root's password"
on a '/root/apiclient login --state /root/st.json' || fail "sign-in on server a"
if on a '/opt/skpanel/current/skpanel image-prep --yes' 2>/dev/null; then
	fail "image-prep wiped a claimed server"
fi

log "a claimed server keeps its identity and setup across a reboot"
on a 'systemctl reboot' || true
sleep 10
wait_ssh a
for _ in $(seq 1 60); do on a 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && break; sleep 2; done
[ "$(identity a)" = "$ID_A" ] || fail "server a changed identity on reboot"
on a '/root/apiclient login --state /root/st.json' || fail "sign-in after the reboot"

log "the image checks passed on Ubuntu $UBUNTU"
