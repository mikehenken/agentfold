#!/bin/sh
# Restart the local bridge until the machine stops. Never prints the token.
# Install agentfoldd on PATH, or set AGENTFOLDD to the binary.
set -u
bin="${AGENTFOLDD:-agentfoldd}"
addr="${AGENTFOLD_ADDR:-127.0.0.1:8787}"
token_file="${AGENTFOLD_TOKEN_FILE:-$HOME/.config/agentfold/token}"
while true; do
  "$bin" -addr "$addr" -token "$token_file"
  sleep 1
done
