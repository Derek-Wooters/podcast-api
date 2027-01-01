#!/usr/bin/env bash
# Fetch new podcast data and rebuild the database if it changed.
# Options are passed to the importer: --force, --skip-download.
set -euo pipefail
source "$(dirname "$0")/env.sh"
lock "$0" "$@"

before="$(stamp)"
"$ROOT/bin/importer" -data "$DATA" "$@"

# The server keeps reading the old file until it restarts.
if [ "$(stamp)" != "$before" ] && systemctl --user is-active --quiet podcast-api; then
	systemctl --user restart podcast-api
	if ! healthy; then
		echo "the server does not work with the new database" >&2
		restore_database
		systemctl --user restart podcast-api
		healthy || echo "the server is still not healthy" >&2
		exit 1
	fi
fi
