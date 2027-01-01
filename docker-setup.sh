#!/usr/bin/env bash
# Set up, start or update the Docker version. Run as your normal user; it uses sudo only if Docker needs it.
#   docker-setup.sh                      listen on port 8090, keep the data in ./data
#   PODCAST_PORT=8091 docker-setup.sh    choose settings for a new .env
# It is safe to run again, and never changes an existing .env. See DOCKER.md.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

[ "$(id -u)" -ne 0 ] || { echo "run this as your normal user, not as root or with sudo" >&2; exit 1; }
source ./docker-env.sh

if [ -f .env ]; then
	echo "keeping the existing .env"
else
	data="${PODCAST_DATA:-$PWD/data}"
	[[ "$data" == /* ]] || fail "PODCAST_DATA must be a full path"
	printf 'PUID=%s\nPGID=%s\nPODCAST_PORT=%s\nPODCAST_DATA=%s\n' \
		"$(id -u)" "$(id -g)" "${PODCAST_PORT:-8090}" "$data" >.env
	echo "wrote .env"
fi
read_settings

# Made here, because Docker would create a missing folder owned by root.
mkdir -p "$data"
[ -w "$data" ] || fail "$data is not writable by you; fix with: sudo chown -R $(id -u):$(id -g) $data"

if [ -z "$("${docker[@]}" compose ps -q server)" ] && (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
	fail "port $port is already in use; stop what is using it, or change PODCAST_PORT in .env"
fi

lock_data

# Keep the image in use, to go back to.
previous=""
if "${docker[@]}" image inspect podcast-api >/dev/null 2>&1; then
	"${docker[@]}" tag podcast-api podcast-api:previous
	previous=yes
fi

# If the build or the data fails, the running server is left as it was.
back_to_previous_image() { [ -z "$previous" ] || "${docker[@]}" tag podcast-api:previous podcast-api; }
"${docker[@]}" compose build
before="$(stamp)"
if ! "${docker[@]}" compose run --rm -T importer importer -data /data -check; then
	echo "building the database; this may download about 2 GB and takes a while"
	if ! "${docker[@]}" compose run --rm -T importer; then
		back_to_previous_image
		fail "the database could not be built; nothing was deployed"
	fi
fi

start_server
if ! healthy; then
	echo "the server did not become healthy:" >&2
	"${docker[@]}" compose logs --tail 20 server >&2
	if [ -n "$previous" ]; then
		back_to_previous_image
		[ "$(stamp)" = "$before" ] || restore_database
		start_server
		echo "previous version restored" >&2
		healthy || echo "the previous version is not healthy either" >&2
	fi
	exit 1
fi
echo "ready at http://127.0.0.1:$port, on this machine only"
echo "to update the data every week, see DOCKER.md"
