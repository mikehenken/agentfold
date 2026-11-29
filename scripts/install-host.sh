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
cp "$root/scripts/agentfoldd-supervise.sh" "$HOME/.local/bin/agentfoldd-supervise.sh"
chmod 755 "$HOME/.local/bin/agentfoldd" "$HOME/.local/bin/agentfoldd-supervise.sh"
echo "bridge binary: $HOME/.local/bin/agentfoldd"
termux_bin=/data/data/com.termux/files/usr/bin
if [ -d "$termux_bin" ]; then
  cp "$root/scripts/termux-agentfold" "$termux_bin/agentfold"
  chmod 755 "$termux_bin/agentfold"
  echo "termux starter: $termux_bin/agentfold"
fi
exec "$root/scripts/check-host.sh"
