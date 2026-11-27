#!/bin/sh
# Build the local bridge and print what is still missing.
# Does not print the token or the account line.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root/bridge"
go test ./...
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/agentfoldd" .
echo "bridge binary: $HOME/.local/bin/agentfoldd"
exec "$root/scripts/check-host.sh"
