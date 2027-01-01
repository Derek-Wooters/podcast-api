#!/usr/bin/env bash
# Fetch new podcast data and rebuild the database if it changed.
# Options are passed to the importer: --force, --skip-download.
set -euo pipefail
source "$(dirname "$0")/env.sh"
lock "$0" "$@"

stamp() { stat -c %Y "$DATA/shows.db" 2>/dev/null || echo none; }

before="$(stamp)"
"$ROOT/bin/importer" -data "$DATA" "$@"

# The server keeps reading the old file until it restarts.
if [ "$(stamp)" != "$before" ] && systemctl --user is-active --quiet podcast-api; then
	systemctl --user restart podcast-api
	healthy || { echo "server did not come back after the update" >&2; exit 1; }
fi
