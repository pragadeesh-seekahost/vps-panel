#!/usr/bin/env bash
# shellcheck disable=SC2016 # single-quoted commands are expanded inside the VM
# usage: test/vm/run.sh <jammy|noble|resolute> <panel tarball> <apiclient binary>
# VM_MEMORY_MB sets the VM's memory: 4096 (the default) or 1024 for the smallest VPS plans.
set -euo pipefail

CODENAME=$1
TARBALL=$(realpath "$2")
CLIENT=$(realpath "$3")
WORK=$(mktemp -d)
CACHE=${VM_CACHE:-$HOME/.cache/skpanel-vm}
ROOT_PASSWORD="vm-Root-$(head -c 9 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"
DOMAIN=shop.vm-test.example
SSH_PORT=2222
MEMORY_MB=${VM_MEMORY_MB:-4096}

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

wait_ssh() {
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

client() {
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

log "booting the VM (KVM, 2 CPUs, $MEMORY_MB MB, no swap)"
qemu-system-x86_64 -machine accel=kvm -cpu host -smp 2 -m "$MEMORY_MB" \
	-drive "file=$WORK/disk.qcow2,if=virtio" -drive "file=$WORK/seed.iso,if=virtio,format=raw" \
	-nic "user,model=virtio,hostfwd=tcp:127.0.0.1:$SSH_PORT-:22" \
	-display none -serial "file:$WORK/serial.log" -daemonize -pidfile "$WORK/qemu.pid"
wait_ssh 600
vm 'cloud-init status --wait >/dev/null; . /etc/os-release; echo "$PRETTY_NAME, kernel $(uname -r), $(nproc) CPUs, $(free -m | awk "/Mem:/ {print \$2}") MB"'

log "installing the panel as a customer would"
scp -q -i "$WORK/key" -P "$SSH_PORT" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
	"$TARBALL" "$CLIENT" root@127.0.0.1:/root/
vm "cd /root && tar -xzf $(basename "$TARBALL") && ./$(basename "$TARBALL" .tar.gz)/install.sh" || fail "install.sh failed"
vm "echo '127.0.0.1 $DOMAIN py.$DOMAIN node.$DOMAIN' >> /etc/hosts"
client claim --root-password "'$ROOT_PASSWORD'" || fail "claim"
client vm-setup || fail "setting the server up"
vm 'free -m; swapon --show'

log "1. a real reboot"
reboot_vm
client vm-verify || fail "after a reboot"

log "2. a completely full disk, then a reboot with it full"
vm 'test "$(stat -c %s /var/lib/skpanel/reserve)" -eq 8388608' || fail "the panel keeps no room in reserve for a full disk"
vm 'fallocate -l "$(df --output=avail -B1 / | tail -n 1)" /fill-1; dd if=/dev/zero of=/fill-2 bs=1M status=none 2>/dev/null; sync; df -h / | tail -n 1'
check_full() {
	vm 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' || fail "$1: the panel does not answer"
	vm 'systemctl is-active --quiet nginx' || fail "$1: Nginx is down"
	code=$(vm "curl -s -o /dev/null -w '%{http_code}' -H 'Host: $DOMAIN' http://127.0.0.1/")
	echo "$1: panel answers; the website answers with HTTP $code"
}
check_full "disk full"
# Stopped cleanly, the panel's database lets go of its working files; filling that room too means
# the panel starts with no room at all, as when something else takes it first during a reboot.
vm 'systemctl stop skpanel; dd if=/dev/zero of=/fill-3 bs=64K status=none 2>/dev/null; sync; df -h / | tail -n 1; systemctl start skpanel'
for _ in $(seq 1 20); do vm 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && break; sleep 3; done
check_full "started with no room at all"
vm 'test ! -e /var/lib/skpanel/reserve' || fail "the panel did not release its reserve on the full disk"
reboot_vm
for _ in $(seq 1 40); do vm 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && break; sleep 3; done
check_full "rebooted with the disk full"
vm 'systemctl --failed --no-legend --plain | sed "s/^/  failed: /"' || true
vm 'rm -f /fill-1 /fill-2 /fill-3; df -h / | tail -n 1'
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

log "the VM checks passed on Ubuntu $CODENAME with $MEMORY_MB MB"
