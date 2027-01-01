#!/usr/bin/env bash
# Fetch new podcast data for the Docker version, and restart the server if it changed.
# Options are passed to the importer: --force, --skip-download. Root may run it, from cron.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
source ./docker-env.sh
read_settings
[ -d "$data" ] || fail "$data does not exist; run docker-setup.sh first"
lock_data

before="$(stamp)"
"${docker[@]}" compose run --rm -T importer sh -c 'mkdir -p /data/tmp && exec importer -data /data "$@"' sh "$@"

# The server keeps reading the old file until it restarts.
if [ "$(stamp)" != "$before" ] && [ -n "$("${docker[@]}" compose ps -q server)" ]; then
	"${docker[@]}" compose restart server
	if ! healthy; then
		echo "the server does not work with the new database" >&2
		restore_database
		"${docker[@]}" compose restart server
		healthy || echo "the server is still not healthy" >&2
		exit 1
	fi
fi
