# shellcheck shell=bash
# Shared by docker-setup.sh and docker-update.sh. Source it from the clone; do not run it.

fail() {
	echo "$*" >&2
	exit 1
}

command -v docker >/dev/null || fail "Docker is not installed: https://docs.docker.com/engine/install/"

docker=(docker)
docker info >/dev/null 2>&1 || docker=(sudo docker)
"${docker[@]}" compose version >/dev/null 2>&1 || fail "Docker is not running, or the Compose plugin is missing"

# Call after .env exists. From here .env is the only source, as it is for docker compose commands.
read_settings() {
	unset PUID PGID PODCAST_PORT PODCAST_DATA
	port="$(setting PODCAST_PORT)"
	port="${port:-8090}"
	data="$(setting PODCAST_DATA)"
	data="${data:-./data}"
}
setting() { [ ! -f .env ] || sed -n "s/^$1=//p" .env | tail -n 1; }

# Setup and the weekly update must not overlap. The lock is released when the script ends.
lock_data() {
	command -v flock >/dev/null || return 0
	exec 9<"$data"
	flock 9
}

# Identifies the database in use, to tell whether the importer replaced it.
stamp() { stat -c %Y "$data/shows.db" 2>/dev/null || echo none; }

# The importer keeps the database it replaced. Put that one back.
restore_database() {
	[ -f "$data/shows.db.prev" ] || return 0
	mv -f "$data/shows.db.prev" "$data/shows.db"
	echo "previous database restored" >&2
}

start_server() { "${docker[@]}" compose up -d --force-recreate --no-build server; }

# The server answers, and a search finds something.
healthy() {
	for _ in $(seq 30); do
		if "${docker[@]}" compose exec -T server wget -qO- http://127.0.0.1:8090/health >/dev/null 2>&1 &&
			"${docker[@]}" compose exec -T server wget -qO- "http://127.0.0.1:8090/search?term=news&limit=1" 2>/dev/null |
			grep -q feedUrl; then
			return 0
		fi
		sleep 1
	done
	return 1
}
