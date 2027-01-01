#!/usr/bin/env bash
# Pull the latest code, test it, build it and restart the server.
#   deploy.sh           code changes
#   deploy.sh --data    also fetch new data and rebuild the database
# The database is rebuilt anyway if the new code needs a different format.
set -euo pipefail
source "$(dirname "$0")/env.sh"
lock "$0" "$@"

install_units() {
	mkdir -p "$HOME/.config/systemd/user"
	# The units name ~/podcast-api; point them at wherever this clone is.
	local unit
	for unit in "$ROOT"/deploy/*.service "$ROOT"/deploy/*.timer; do
		sed "s|%h/podcast-api|$ROOT|g" "$unit" >"$HOME/.config/systemd/user/$(basename "$unit")"
	done
	systemctl --user daemon-reload
}

# A function, so bash has read all of it before git pull can change this file.
main() {
	local data="${1:-}"
	if [ -n "$data" ] && [ "$data" != "--data" ]; then
		echo "usage: deploy.sh [--data]" >&2
		exit 2
	fi
	require_free_port
	cd "$ROOT"
	git pull --ff-only
	go test ./...

	rm -rf bin.new
	go build -o bin.new/ ./cmd/server ./cmd/importer ./cmd/search

	# Data first, with the new importer. The running server keeps the old file open, so if this
	# fails nothing has changed.
	local before
	before="$(stamp)"
	if [ "$data" = "--data" ]; then
		bin.new/importer -data "$DATA" --force || fail "the data update failed; nothing was deployed"
	elif ! bin.new/importer -data "$DATA" -check; then
		echo "building the database; this takes a while"
		bin.new/importer -data "$DATA" || fail "the data update failed; nothing was deployed"
	fi

	mkdir -p bin
	rm -rf bin.prev
	cp -R bin bin.prev
	mv bin.new/* bin/
	rmdir bin.new
	install_units

	systemctl --user enable --quiet podcast-api podcast-api-update.timer
	systemctl --user restart podcast-api
	systemctl --user start podcast-api-update.timer
	if ! healthy; then
		echo "new version is not healthy" >&2
		if [ -x bin.prev/server ]; then
			# Not cp: a program that is running cannot be written to.
			mv -f bin.prev/* bin/
			[ "$(stamp)" = "$before" ] || restore_database
			systemctl --user restart podcast-api
			echo "previous version restored" >&2
			healthy || echo "the previous version is not healthy either" >&2
		fi
		exit 1
	fi
	echo "deployed $(git rev-parse --short HEAD)"
}

main "$@"
exit
