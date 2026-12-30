# shellcheck shell=bash
# Servers as QEMU VMs for tests: each is named, has its own SSH port on 127.0.0.1 and is reached
# as root. Needs WORK, ROOT_PASSWORD and fail (from test/integration/lib.sh).

on() {
	local n=$1
	shift
	ssh -i "$WORK/key" -p "$(cat "$WORK/$n.port")" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o ConnectTimeout=5 -o ServerAliveInterval=10 -o LogLevel=ERROR root@127.0.0.1 "$@"
}

copy_to() {
	scp -q -i "$WORK/key" -P "$(cat "$WORK/$1.port")" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-o LogLevel=ERROR "$2" "root@127.0.0.1:$3"
}

wait_ssh() {
	local end=$((SECONDS + 600))
	until on "$1" true 2>/dev/null; do
		[ $SECONDS -lt $end ] || fail "server $1 did not come up over SSH in 10 minutes"
		sleep 3
	done
}

wait_panel() {
	for _ in $(seq 1 60); do on "$1" 'curl -fsk -o /dev/null https://127.0.0.1:8443/healthz' 2>/dev/null && return 0; sleep 2; done
	fail "server $1: the panel does not answer"
}

servers() {
	for p in "$WORK"/*.port; do
		if [ -e "$p" ]; then basename "$p" .port; fi
	done
}

# boot starts server n from a base image on a disk of the plan's size, with root's password and
# SSH key set by cloud-init as Virtualizor does. Extra cloud-config lines come from the third
# argument.
boot() {
	local n=$1 base=$2 extra=${3:-} port
	port=$((2231 + $(servers | wc -l)))
	[ -f "$WORK/key" ] || ssh-keygen -q -t ed25519 -N '' -f "$WORK/key"
	echo "$port" >"$WORK/$n.port"
	qemu-img create -q -f qcow2 -b "$(realpath "$base")" -F qcow2 "$WORK/$n.qcow2" 25G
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
$extra
EOF
	printf 'instance-id: vps-%s\nlocal-hostname: vps-%s\n' "$n" "$n" >"$WORK/$n.meta-data"
	cloud-localds "$WORK/$n.seed.iso" "$WORK/$n.user-data" "$WORK/$n.meta-data"
	qemu-system-x86_64 -machine accel=kvm -cpu host -smp 2 -m 2048 \
		-drive "file=$WORK/$n.qcow2,if=virtio" -drive "file=$WORK/$n.seed.iso,if=virtio,format=raw" \
		-nic "user,model=virtio,hostfwd=tcp:127.0.0.1:$port-:22" \
		-display none -serial "file:$WORK/$n.serial" -daemonize -pidfile "$WORK/$n.pid"
}

# stop_servers stops every server; after a failure (status not 0) it first prints each one's
# console and panel logs.
stop_servers() {
	local status=$1
	for n in $(servers); do
		if [ "$status" -ne 0 ]; then
			echo "---- server $n console (last lines) ----"
			tail -n 60 "$WORK/$n.serial" || true
			on "$n" 'journalctl -b --no-pager -n 80 -u skpanel-firstboot -u skpanel -u skpanel-agent -u skpanel-update -u cloud-init' 2>/dev/null || true
		fi
		if [ -f "$WORK/$n.pid" ]; then kill "$(cat "$WORK/$n.pid")" 2>/dev/null || true; fi
	done
}
