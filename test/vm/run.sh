#!/usr/bin/env bash
# Single-quoted commands are expanded inside the VM, on purpose.
# shellcheck disable=SC2016
# Real-VM resilience test: boots an Ubuntu cloud image in QEMU/KVM (a real
# kernel, systemd and disk, unlike the CI runner itself), installs the panel
# as a customer would and then:
#   1. reboots for real: everything must come back by itself;
#   2. fills the disk completely and reboots: the panel must still start so
#      the owner can see why; after freeing space everything recovers;
#   3. runs a process that eats all memory: the kernel's out-of-memory
#      killer must take it, not the panel or the agent.
#
# usage: test/vm/run.sh <jammy|noble> <panel tarball> <apiclient binary>
set -euo pipefail

CODENAME=$1
TARBALL=$(realpath "$2")
CLIENT=$(realpath "$3")
WORK=$(mktemp -d)
CACHE=${VM_CACHE:-$HOME/.cache/skpanel-vm}
ROOT_PASSWORD="vm-Root-$(head -c 9 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"
DOMAIN=shop.vm-test.example
SSH_PORT=2222

# shellcheck source=test/integration/lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/../integration/lib.sh"

on_exit() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "---- VM console (last lines) ----"
		tail -n 60 "$WORK/serial.log" 2>/dev/null || true
		vm 'journalctl -b --no-pager -n 120 -u skpanel -u skpanel-agent -u mariadb -u nginx' 2>/dev/null || true
	fi
	if [ -f "$WORK/qemu.pid" ]; then
		kill "$(cat "$WORK/qemu.pid")" 2>/dev/null || true
	fi
	rm -rf "$WORK"
	exit "$status"
}
trap on_exit EXIT

vm() {
	ssh -i "$WORK/key" -p "$SSH_PORT" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o ConnectTimeout=5 -o ServerAliveInterval=10 -o LogLevel=ERROR root@127.0.0.1 "$@"
}

wait_ssh() { # seconds
	local end=$((SECONDS + $1))
	until vm true 2>/dev/null; do
		[ $SECONDS -lt $end ] || fail "the VM did not come up over SSH in $1 s"
		sleep 3
	done
}

boot_id() { vm cat /proc/sys/kernel/random/boot_id; }

reboot_vm() {
	local before
	before=$(boot_id)
	vm 'systemctl reboot' || true
	sleep 10
	wait_ssh 300
	[ "$(boot_id)" != "$before" ] || fail "the VM did not reboot"
}

client() { # command [args]
	local cmd=$1
	shift
	vm "/root/apiclient $cmd --state /root/st.json --domain $DOMAIN $*"
}

log "Ubuntu $CODENAME cloud image"
mkdir -p "$CACHE"
IMG="$CACHE/$CODENAME.img"
if [ ! -s "$IMG" ]; then
	curl -fsSL --retry 3 -o "$IMG.part" "https://cloud-images.ubuntu.com/$CODENAME/current/$CODENAME-server-cloudimg-amd64.img"
	mv "$IMG.part" "$IMG"
fi
qemu-img create -q -f qcow2 -b "$IMG" -F qcow2 "$WORK/disk.qcow2" 16G
ssh-keygen -q -t ed25519 -N '' -f "$WORK/key"
cat >"$WORK/user-data" <<EOF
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
printf 'instance-id: skpanel-vm\nlocal-hostname: skpanel-vm\n' >"$WORK/meta-data"
cloud-localds "$WORK/seed.iso" "$WORK/user-data" "$WORK/meta-data"

log "booting the VM (KVM, 2 CPUs, 4 GB, the smallest plan)"
qemu-system-x86_64 -machine accel=kvm -cpu host -smp 2 -m 4096 \
	-drive "file=$WORK/disk.qcow2,if=virtio" -drive "file=$WORK/seed.iso,if=virtio,format=raw" \
	-nic "user,model=virtio,hostfwd=tcp:127.0.0.1:$SSH_PORT-:22" \
	-display none -serial "file:$WORK/serial.log" -daemonize -pidfile "$WORK/qemu.pid"
wait_ssh 600
vm 'cloud-init status --wait >/dev/null; . /etc/os-release; echo "$PRETTY_NAME, kernel $(uname -r), $(nproc) CPUs, $(free -m | awk "/Mem:/ {print \$2}") MB"'

log "installing the panel as a customer would"
scp -q -i "$WORK/key" -P "$SSH_PORT" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
	"$TARBALL" "$CLIENT" root@127.0.0.1:/root/
vm "cd /root && tar -xzf $(basename "$TARBALL") && ./$(basename "$TARBALL" .tar.gz)/install.sh" || fail "install.sh failed"
vm "echo '127.0.0.1 $DOMAIN py.$DOMAIN' >> /etc/hosts"
client claim --root-password "'$ROOT_PASSWORD'" || fail "claim"
client vm-setup || fail "setting the server up"

log "1. a real reboot"
reboot_vm
client vm-verify || fail "after a reboot"

log "2. a completely full disk, then a reboot with it full"
vm 'fallocate -l "$(df --output=avail -B1 / | tail -n 1)" /fill-1; dd if=/dev/zero of=/fill-2 bs=1M status=none 2>/dev/null; sync; df -h / | tail -n 1'
check_full() { # what
	vm 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' || fail "$1: the panel does not answer"
	vm 'systemctl is-active --quiet nginx' || fail "$1: Nginx is down"
	code=$(vm "curl -s -o /dev/null -w '%{http_code}' -H 'Host: $DOMAIN' http://127.0.0.1/")
	echo "$1: panel answers; the website answers with HTTP $code"
}
check_full "disk full"
reboot_vm
for _ in $(seq 1 40); do vm 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && break; sleep 3; done
check_full "rebooted with the disk full"
vm 'systemctl --failed --no-legend --plain | sed "s/^/  failed: /"' || true
vm 'rm -f /fill-1 /fill-2; df -h / | tail -n 1'
client vm-verify || fail "after freeing the disk"

log "3. a process eats all the memory"
PIDS=$(vm 'systemctl show -p MainPID --value skpanel skpanel-agent | tr "\n" " "')
if vm 'python3 -c "a = []
while True: a.append(bytearray(64 << 20))"'; then
	fail "the memory eater was not stopped"
fi
vm 'journalctl -k --no-pager | grep -i "killed process" | tail -n 3'
[ "$(vm 'systemctl show -p MainPID --value skpanel skpanel-agent | tr "\n" " "')" = "$PIDS" ] ||
	fail "the out-of-memory killer took the panel or the agent"
client vm-verify || fail "after running out of memory"

log "the VM checks passed on Ubuntu $CODENAME"
