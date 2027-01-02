#!/usr/bin/env bash
# Pull the latest code, test it, build it and restart the server.
#   deploy.sh           code changes
#   deploy.sh --data    also fetch new data and rebuild the database
# The database is rebuilt anyway if the new code needs a different format.
set -euo pipefail
source "$(dirname "$0")/env.sh"
lock "$0" "$@"

UNITS="$HOME/.config/systemd/user"
SANDBOX="podcast-api.service.d/sandbox.conf"

# The units name ~/podcast-api; point them at wherever this clone is.
localize() { sed "s|%h/podcast-api|$ROOT|g" "$1"; }

install_units() {
	mkdir -p "$UNITS/$(dirname "$SANDBOX")"
	local unit
	for unit in "$ROOT"/deploy/*.service "$ROOT"/deploy/*.timer; do
		localize "$unit" >"$UNITS/$(basename "$unit")"
	done
	if can_sandbox; then
		localize "$ROOT/deploy/sandbox.conf" >"$UNITS/$SANDBOX"
	else
		rm -f "$UNITS/$SANDBOX"
		echo "warning: this system does not let user services hide files, so the server could read" >&2
		echo "yours if it were broken into; see \"Isolation\" in the README" >&2
	fi
	systemctl --user daemon-reload
}

# Try the sandbox on a program that does nothing. Some systems do not let users make namespaces.
can_sandbox() {
	local setting options=()
	while read -r setting; do
		options+=(-p "$setting")
	done < <(localize "$ROOT/deploy/sandbox.conf" | grep -E '^[A-Za-z]+=')
	systemd-run --user --wait --quiet "${options[@]}" true
}

# Only our own files: "systemctl --user edit" keeps its changes next to them.
OUR_UNITS=(podcast-api.service podcast-api-update.service podcast-api-update.timer "$SANDBOX")

save_units() {
	local file
	for file in "${OUR_UNITS[@]}"; do
		[ ! -f "$UNITS/$file" ] || install -D -m 644 "$UNITS/$file" "bin.prev/units/$file"
	done
}

restore_units() {
	local file
	for file in "${OUR_UNITS[@]}"; do
		rm -f "$UNITS/$file"
		[ ! -f "bin.prev/units/$file" ] || install -D -m 644 "bin.prev/units/$file" "$UNITS/$file"
	done
	rm -rf bin.prev/units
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
	save_units
	mv bin.new/* bin/
	rmdir bin.new
	install_units

	systemctl --user enable --quiet podcast-api podcast-api-update.timer
	systemctl --user restart podcast-api
	systemctl --user start podcast-api-update.timer
	if ! healthy; then
		echo "new version is not healthy" >&2
		if [ -x bin.prev/server ]; then
			restore_units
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
