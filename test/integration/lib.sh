# shellcheck shell=bash

log() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
fail() { printf '\n\033[1;31mFAIL: %s\033[0m\n' "$*" >&2; exit 1; }

current() { basename "$(readlink /opt/skpanel/current)"; }

os_name() { sed -n 's/^PRETTY_NAME="\(.*\)"/\1/p' /etc/os-release; }

healthy_version() { curl -fsk https://127.0.0.1:8443/healthz | python3 -c 'import json,sys; print(json.load(sys.stdin)["version"])'; }

wait_healthy() {
	for _ in $(seq 1 60); do
		[ "$(healthy_version 2>/dev/null || true)" = "$1" ] && return 0
		sleep 1
	done
	fail "panel did not report healthy version $1"
}

# The machine's architecture as release names spell it: amd64 or arm64.
ARCH=$(uname -m | sed -e 's/^x86_64$/amd64/' -e 's/^aarch64$/arm64/')

build_tarball() {
	local src=$1 v=$2 root=${3:-} name="skpanel_${2}_linux_${ARCH}"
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

# cloud_image prints the path of Ubuntu's cloud image for codename, downloaded once into CACHE.
cloud_image() {
	local img="$CACHE/$1.img"
	mkdir -p "$CACHE"
	if [ ! -s "$img" ]; then
		curl -fsSL --retry 3 -o "$img.part" "https://cloud-images.ubuntu.com/$1/current/$1-server-cloudimg-amd64.img"
		mv "$img.part" "$img"
	fi
	echo "$img"
}

# serve_https serves dir over HTTPS as name on port of this machine, under a certificate this
# machine trusts (also left in $WORK/name.crt for other machines), and sets HTTPS_PID.
serve_https() {
	local name=$1 port=$2 dir=$3
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj "/CN=$name" \
		-addext "subjectAltName=DNS:$name" -keyout "$WORK/$name.key" -out "$WORK/$name.crt" 2>/dev/null
	cp "$WORK/$name.crt" "/usr/local/share/ca-certificates/skpanel-test-$name.crt"
	update-ca-certificates >/dev/null
	grep -q " $name\$" /etc/hosts || echo "127.0.0.1 $name" >>/etc/hosts
	python3 -c '
import functools, http.server, ssl, sys
port, root, cert, key = sys.argv[1:]
server = http.server.ThreadingHTTPServer(("127.0.0.1", int(port)), functools.partial(http.server.SimpleHTTPRequestHandler, directory=root))
tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
tls.load_cert_chain(cert, key)
server.socket = tls.wrap_socket(server.socket, server_side=True)
server.serve_forever()
' "$port" "$dir" "$WORK/$name.crt" "$WORK/$name.key" >"$WORK/$name.log" 2>&1 &
	# shellcheck disable=SC2034 # read by the calling script
	HTTPS_PID=$!
	for _ in $(seq 1 50); do curl -fsS -o /dev/null "https://$name:$port/" 2>/dev/null && return 0; sleep 0.2; done
	fail "the HTTPS server for $name does not answer: $(cat "$WORK/$name.log")"
}

# Installs the web stack through the panel while recording every program that listens on port 443,
# even for a moment, so a clash over the port can be traced to its program.
stack_install() {
	local pid
	free_port_443
	echo "listening before the web stack install:"
	ss -Hltnp | sed 's/^/  /'
	(while :; do ss -Hltnp 'sport = :443' 2>/dev/null; sleep 0.2; done) >"$WORK/port443.log" &
	pid=$!
	if ! "$WORK/apiclient" stack-install --state "$STATE"; then
		kill "$pid" 2>/dev/null || true
		port443_report
		fail "web stack install"
	fi
	kill "$pid" 2>/dev/null || true
	port443_report
}

free_port_443() {
	# Some GitHub machines (1 in 20 seen on 17 December) run GitHub's own "outbound-proxy" on
	# 127.0.0.2:443, which keeps Nginx off port 443 on every address. A customer's server would have
	# to free the port the same way; the panel's error names the program.
	local pid unit steering
	for pid in $(ss -Hltnp 'sport = :443' | grep -o '"outbound-proxy",pid=[0-9]*' | cut -d= -f2); do
		unit=$(ps -o unit= -p "$pid" | tr -d ' ')
		echo "stopping the runner's outbound-proxy (process $pid, unit ${unit:-none}): it holds port 443"
		ps -o pid,user,args -p "$pid" || true
		grep -n '127\.0\.0\.2' /etc/hosts || true
		echo "api.github.com before: $(getent ahostsv4 api.github.com | awk 'NR==1 {print $1}')"
		resolvectl dns 2>/dev/null || true
		steering=$(steering_dns_servers)
		case "$unit" in "" | - | init.scope) kill "$pid" ;; *) systemctl stop "$unit" ;; esac
		for _ in $(seq 1 20); do ss -Hltn 'sport = :443' | grep -q . || break; sleep 0.5; done
		unsteer_outbound_proxy "$steering"
	done
}

# The DNS servers in /etc/resolv.conf that answer api.github.com with a loopback address: the
# runner's (seen: 127.0.0.100) sends it to the outbound-proxy. They are asked while the proxy runs:
# once it stops they fall silent, and one that comes back later (23 December, twice, minutes after
# the stop) sends Composer's downloads to Nginx.
steering_dns_servers() {
	command -v dig >/dev/null || DEBIAN_FRONTEND=noninteractive apt-get install -y -q dnsutils >/dev/null
	local ns answer servers
	mapfile -t servers < <(awk '$1 == "nameserver" {print $2}' /etc/resolv.conf)
	for ns in "${servers[@]}"; do
		answer=$(dig +short +time=2 +tries=2 "@$ns" api.github.com A 2>/dev/null | tail -n 1) || true
		echo "DNS server $ns answers api.github.com with ${answer:-nothing}" >&2
		case "$answer" in 127.*) echo "$ns" ;; esac
	done
}

# The outbound-proxy handles some hosts' HTTPS (api.github.com, which Composer uses), so traffic is
# steered to it on 127.0.0.2. Once Nginx holds port 443 that traffic would reach Nginx instead, so
# stopping the proxy means undoing the steering too, then checking those hosts are reached directly.
# The argument lists the DNS servers that steer.
unsteer_outbound_proxy() {
	local rule ns
	{ iptables -t nat -S 2>/dev/null | grep -F '127.0.0.2' || true; } | while read -r rule; do
		echo "removing the steering rule: $rule"
		# iptables prints the rule quoted as it reads it back (comments may hold spaces).
		eval "iptables -t nat ${rule/-A/-D}"
	done
	for ns in $1; do
		echo "removing the DNS server $ns from /etc/resolv.conf: it sends api.github.com to the proxy"
		sed -i "/^nameserver ${ns//./\\.}\$/d" /etc/resolv.conf
	done
	resolvectl flush-caches 2>/dev/null || true
	grep '^nameserver' /etc/resolv.conf || true
	echo "api.github.com now: $(getent ahostsv4 api.github.com | awk 'NR==1 {print $1}')"
	local host
	for host in proxy.golang.org api.github.com github.com; do
		curl -sS -o /dev/null --max-time 20 "https://$host/" && continue
		iptables -t nat -S 2>/dev/null
		fail "$host is not reached directly without the runner's outbound-proxy"
	done
}

port443_report() {
	echo "programs seen on port 443 during the install:"
	grep -o '("[^"]*",pid=[0-9]*' "$WORK/port443.log" | tr -d '(' | sort -u | sed 's/^/  /' || echo "  none"
}

# CI runner images ship MySQL, which conflicts with MariaDB, and a stopped PostgreSQL, which the
# panel would take for the owner's own and refuse to back up websites without; they may also run
# Apache on port 80. A customer's fresh server has none of these.
clear_runner_services() {
	if dpkg -l 'mysql-server*' 2>/dev/null | grep -q '^ii'; then
		systemctl stop mysql 2>/dev/null || true
		DEBIAN_FRONTEND=noninteractive apt-get purge -y -q 'mysql-server*' 'mysql-client*' mysql-common >/dev/null
		rm -rf /var/lib/mysql /var/log/mysql
	fi
	if dpkg -l 'postgresql*' 2>/dev/null | grep -q '^ii'; then
		systemctl stop postgresql 2>/dev/null || true
		DEBIAN_FRONTEND=noninteractive apt-get purge -y -q 'postgresql*' >/dev/null
		rm -rf /var/lib/postgresql /etc/postgresql /var/log/postgresql
	fi
	systemctl stop apache2 2>/dev/null || true
}

# Starts Pebble, a local ACME server, and points the panel (running version $1) at it.
# Leaves PEBBLE_PID set and Pebble's root certificate in $WORK/pebble-root.pem.
start_pebble() {
	local src
	GOBIN="$WORK/bin" "$GO" install github.com/letsencrypt/pebble/v2/cmd/pebble@v2.8.0
	src=$("$GO" env GOMODCACHE)/github.com/letsencrypt/pebble/v2@v2.8.0/test
	sed -e 's/"httpPort": 5002/"httpPort": 80/' -e "s|test/certs|$src/certs|g" \
		"$src/config/pebble-config.json" >"$WORK/pebble.json"
	(cd "$WORK" && PEBBLE_VA_NOSLEEP=1 PEBBLE_WFE_NONCEREJECT=0 exec "$WORK/bin/pebble" -config "$WORK/pebble.json" >"$WORK/pebble.log" 2>&1) &
	# shellcheck disable=SC2034 # the caller's exit trap stops it
	PEBBLE_PID=$!
	for _ in $(seq 1 30); do curl -fsk https://localhost:14000/dir >/dev/null 2>&1 && break; sleep 1; done
	install -m 0644 "$src/certs/pebble.minica.pem" /etc/skpanel/acme-test-ca.pem
	cat >>/etc/skpanel/config.toml <<TOML

[acme]
directory_url = "https://localhost:14000/dir"
ca_file = "/etc/skpanel/acme-test-ca.pem"
TOML
	systemctl restart skpanel
	wait_healthy "$1"
	curl -fsk https://localhost:15000/roots/0 >"$WORK/pebble-root.pem"
}
