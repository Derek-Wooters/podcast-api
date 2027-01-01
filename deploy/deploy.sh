#!/usr/bin/env bash
# Pull the latest code, test it, build it and restart the server.
#   deploy.sh           code changes
#   deploy.sh --data    also rebuild the database (changes to indexing or ordering)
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
	mkdir -p bin
	rm -rf bin.prev
	cp -R bin bin.prev
	mv bin.new/* bin/
	rmdir bin.new
	install_units

	if [ "$data" = "--data" ]; then
		"$ROOT/deploy/update.sh" --force
	elif [ ! -f "$DATA/shows.db" ]; then
		"$ROOT/deploy/update.sh"
	fi

	systemctl --user enable --quiet podcast-api podcast-api-update.timer
	systemctl --user restart podcast-api
	systemctl --user start podcast-api-update.timer
	if ! healthy; then
		echo "new version is not healthy" >&2
		if [ -x bin.prev/server ]; then
			cp bin.prev/* bin/
			systemctl --user restart podcast-api
			echo "previous version restored" >&2
		fi
		exit 1
	fi
	echo "deployed $(git rev-parse --short HEAD)"
}

main "$@"
exit
