#!/usr/bin/env bash
# One-time setup on the server. Run as your normal user; it asks for sudo only where needed.
set -euo pipefail
source "$(dirname "$0")/env.sh"

GO_VERSION=1.26.12

missing=()
for tool in git curl flock; do
	command -v "$tool" >/dev/null || missing+=("$tool")
done
if [ "${#missing[@]}" -gt 0 ]; then
	sudo apt-get update
	sudo apt-get install -y git curl ca-certificates util-linux
fi

if ! systemctl --user is-active --quiet podcast-api && curl -s -o /dev/null http://127.0.0.1:8090; then
	echo "something else is already using port 8090" >&2
	exit 1
fi

if [ ! -x "$HOME/.local/go/bin/go" ]; then
	file="go$GO_VERSION.linux-amd64.tar.gz"
	curl -fL -o "$DATA/tmp/$file" "https://dl.google.com/go/$file"
	sum="$(curl -fsSL "https://dl.google.com/go/$file.sha256")"
	echo "$sum  $DATA/tmp/$file" | sha256sum -c -
	mkdir -p "$HOME/.local"
	tar -C "$HOME/.local" -xzf "$DATA/tmp/$file"
	rm "$DATA/tmp/$file"
fi

# Keep the services running while nobody is logged in, including after a reboot.
sudo loginctl enable-linger "$USER"

"$ROOT/deploy/deploy.sh"

# Funnel makes this one address public. It forwards only to the API, and port 8443 leaves
# anything already served on 443 alone.
sudo tailscale funnel --bg --https=8443 http://127.0.0.1:8090
tailscale funnel status
