#!/usr/bin/env bash
# Set up and start the Docker version. Run as your normal user; it uses sudo only if Docker needs it.
#   docker-setup.sh                      listen on port 8090, keep the data in ./data
#   PODCAST_PORT=8091 docker-setup.sh    choose settings for a new .env
# It is safe to run again, and never changes an existing .env. See DOCKER.md.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

fail() {
	echo "$*" >&2
	exit 1
}

[ "$(id -u)" -ne 0 ] || fail "run this as your normal user, not as root or with sudo"
command -v docker >/dev/null || fail "Docker is not installed: https://docs.docker.com/engine/install/"

docker=(docker)
docker info >/dev/null 2>&1 || docker=(sudo docker)
"${docker[@]}" compose version >/dev/null 2>&1 || fail "Docker is not running, or the Compose plugin is missing"

if [ -f .env ]; then
	echo "keeping the existing .env"
else
	data="${PODCAST_DATA:-$PWD/data}"
	[[ "$data" == /* ]] || fail "PODCAST_DATA must be a full path"
	printf 'PUID=%s\nPGID=%s\nPODCAST_PORT=%s\nPODCAST_DATA=%s\n' \
		"$(id -u)" "$(id -g)" "${PODCAST_PORT:-8090}" "$data" >.env
	echo "wrote .env"
fi
# From here .env is the only source, as it is for later docker compose commands.
unset PUID PGID PODCAST_PORT PODCAST_DATA

setting() { sed -n "s/^$1=//p" .env | tail -n 1; }
port="$(setting PODCAST_PORT)"
port="${port:-8090}"
data="$(setting PODCAST_DATA)"
data="${data:-./data}"

# Made here, because Docker would create a missing folder owned by root.
mkdir -p "$data"
[ -w "$data" ] || fail "$data is not writable by you; fix with: sudo chown -R $(id -u):$(id -g) $data"

if [ -z "$("${docker[@]}" compose ps -q server)" ] && (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
	fail "port $port is already in use; stop what is using it, or change PODCAST_PORT in .env"
fi

"${docker[@]}" compose build
if [ ! -f "$data/shows.db" ]; then
	echo "building the database; this downloads about 2 GB and takes a while"
	"${docker[@]}" compose run --rm importer
fi
"${docker[@]}" compose up -d --force-recreate server

for _ in $(seq 30); do
	if "${docker[@]}" compose exec -T server wget -qO- http://127.0.0.1:8090/health; then
		printf '\nready at http://127.0.0.1:%s, on this machine only\n' "$port"
		echo "the weekly data update is not scheduled yet: see DOCKER.md"
		exit 0
	fi
	sleep 1
done
fail "the server did not become healthy; see: docker compose logs server"
