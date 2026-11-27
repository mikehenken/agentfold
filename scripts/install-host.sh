#!/bin/sh
# Build the local bridge and print what is still missing.
# Does not print the token or the account line.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root/bridge"
go test ./...
mkdir -p "$HOME/.local/bin"
# Pure Go, no glibc. The same binary runs in Termux and in a proot guest.
CGO_ENABLED=0 go build -o "$HOME/.local/bin/agentfoldd" .
echo "bridge binary: $HOME/.local/bin/agentfoldd"
exec "$root/scripts/check-host.sh"
