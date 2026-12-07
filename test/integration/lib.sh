# shellcheck shell=bash
# Helpers shared by run.sh, upgrade.sh and test/vm/run.sh. They expect
# WORK (a scratch folder) and GO (the go command) to be set.

log() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
fail() { printf '\n\033[1;31mFAIL: %s\033[0m\n' "$*" >&2; exit 1; }

current() { basename "$(readlink /opt/skpanel/current)"; }

os_name() { sed -n 's/^PRETTY_NAME="\(.*\)"/\1/p' /etc/os-release; }

healthy_version() { curl -fsk https://127.0.0.1:8443/healthz | python3 -c 'import json,sys; print(json.load(sys.stdin)["version"])'; }

wait_healthy() { # version
	for _ in $(seq 1 60); do
		[ "$(healthy_version 2>/dev/null || true)" = "$1" ] && return 0
		sleep 1
	done
	fail "panel did not report healthy version $1"
}

# build_tarball SOURCE VERSION [ROOT_JSON]: a release tarball built from the
# SOURCE tree as VERSION, with the update trust anchor if given. Prints its path.
build_tarball() {
	local src=$1 v=$2 root=${3:-} name="skpanel_${2}_linux_amd64"
	local dir="$WORK/build/$name"
	mkdir -p "$dir/systemd" "$dir/motd" "$dir/update"
	(cd "$src" && CGO_ENABLED=0 "$GO" build -trimpath -ldflags "-s -w -X github.com/pragadeesh-seekahost/vps-panel/internal/version.Version=$v" -o "$dir/skpanel" ./cmd/skpanel)
	cp "$src/packaging/install.sh" "$dir/"
	cp "$src/packaging/systemd/"* "$dir/systemd/"
	cp "$src/packaging/motd/90-skpanel" "$dir/motd/"
	if [ -n "$root" ]; then cp "$root" "$dir/update/root.json"; fi
	tar -C "$WORK/build" -czf "$WORK/$name.tar.gz" "$name"
	echo "$WORK/$name.tar.gz"
}
