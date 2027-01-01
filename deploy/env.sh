# shellcheck shell=bash
# Shared by the other scripts. Source it; do not run it.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA="$ROOT/data"

fail() {
	echo "$*" >&2
	exit 1
}

# The services run as your own user, and their files would end up owned by root.
[ "$(id -u)" -ne 0 ] || fail "run this as your normal user, not as root or with sudo"

# The folder is written into the systemd units, which cannot take every character.
[[ "$ROOT" =~ ^[A-Za-z0-9/._-]+$ ]] || fail "move the clone: its path may only hold letters, digits, / . _ -"
export PATH="$HOME/.local/go/bin:$PATH"

# /tmp is held in memory on this kind of system and is too small for a rebuild.
mkdir -p "$DATA/tmp"
export SQLITE_TMPDIR="$DATA/tmp" TMPDIR="$DATA/tmp"

# Makes systemctl --user work from a plain SSH command.
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

# Run the calling script under a lock, so a deploy and the weekly update cannot overlap.
lock() {
	if [ -z "${PODCAST_LOCKED:-}" ]; then
		PODCAST_LOCKED=1 exec flock "$DATA/.lock" "$@"
	fi
}

# Anything else answering on the port, such as the Docker version, would pass for our server in
# the health check.
require_free_port() {
	if ! systemctl --user is-active --quiet podcast-api && curl -s -o /dev/null http://127.0.0.1:8090; then
		fail "something else is already using port 8090 (the Docker version? see DOCKER.md)"
	fi
}

healthy() {
	for _ in $(seq 30); do
		curl -fs http://127.0.0.1:8090/health >/dev/null && return 0
		sleep 1
	done
	return 1
}
