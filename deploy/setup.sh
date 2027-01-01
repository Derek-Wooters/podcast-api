#!/usr/bin/env bash
# One-time setup on the server. Run as your normal user; it asks for sudo only where needed.
#   setup.sh             the API answers on this machine only
#   setup.sh --public    also publish it to the internet with Tailscale Funnel
set -euo pipefail
source "$(dirname "$0")/env.sh"

GO_VERSION=1.26.12

public="${1:-}"
if [ "$#" -gt 1 ] || { [ -n "$public" ] && [ "$public" != "--public" ]; }; then
	echo "usage: setup.sh [--public]" >&2
	exit 2
fi

# Check everything that can stop the setup before the long download and build.
command -v apt-get >/dev/null || fail "this script needs Debian or Ubuntu"
arch="$(dpkg --print-architecture)"
case "$arch" in
amd64 | arm64) ;;
*) fail "unsupported architecture $arch: this needs 64-bit x86 or ARM" ;;
esac
if [ -n "$public" ]; then
	command -v tailscale >/dev/null || fail "--public needs Tailscale: https://tailscale.com/download/linux"
	tailscale status >/dev/null 2>&1 || fail "Tailscale is not connected; run: sudo tailscale up"
fi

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
	file="go$GO_VERSION.linux-$arch.tar.gz"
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

if [ -z "$public" ]; then
	echo "ready at http://127.0.0.1:8090, on this machine only (see the README to share it)"
	exit 0
fi

# Funnel makes this one address public. It forwards only to the API, and port 8443 leaves
# anything already served on 443 alone.
sudo tailscale funnel --bg --https=8443 http://127.0.0.1:8090
tailscale funnel status
