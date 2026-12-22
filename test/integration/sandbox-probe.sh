#!/usr/bin/env bash
# TEMPORARY: which of the agent's sandbox settings stops tar on this Ubuntu.
set -u
apt-get install -y -q strace >/dev/null 2>&1 || true
P=/tmp/probe; rm -rf $P; mkdir -p $P/src/d; echo hi >$P/src/d/f; ln -s f $P/src/d/l; chmod 755 $P/src/d
tar -C $P/src -czf $P/a.tgz d
props=("ProtectKernelModules=yes" "ProtectClock=yes" "ProtectHostname=yes" "LockPersonality=yes" "RestrictRealtime=yes" "RestrictSUIDSGID=yes" "SystemCallArchitectures=native" "RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK")
run() {
	rm -rf $P/out; mkdir -p $P/out
	args=(); for p in "$@"; do args+=(-p "$p"); done
	systemd-run --wait --pipe --quiet "${args[@]}" tar -xzf $P/a.tgz -C $P/out --no-same-owner 2>&1 && echo OK || echo FAILED
}
echo "probe: $(systemctl --version | head -1); kernel $(uname -r)"
echo "probe all: $(run "${props[@]}" | tr '\n' ' ')"
for p in "${props[@]}"; do echo "probe $p: $(run "$p" | tr '\n' ' ')"; done
rm -rf $P/out; mkdir -p $P/out
systemd-run --wait --pipe --quiet -p RestrictSUIDSGID=yes -p ProtectHostname=yes -p ProtectClock=yes -p ProtectKernelModules=yes strace -f -o $P/trace tar -xzf $P/a.tgz -C $P/out --no-same-owner 2>&1 || true
grep -E "ENOSYS|EPERM" $P/trace | head -20 | sed 's/^/probe trace: /'
