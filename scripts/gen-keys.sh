#!/usr/bin/env bash
# Creates the private chain's funded test key in .local/keys.env (gitignored). Never used on any public network.
. "$(dirname "$0")/lib.sh"
mkdir -p .local
if [ ! -f .local/keys.env ]; then
  ensure_tools
  out=$(docker run --rm "$TOOLS_IMAGE" cast wallet new --json)
  addr=$(echo "$out" | sed -E 's/.*"address":"?([^",}]*).*/\1/')
  key=$(echo "$out" | sed -E 's/.*"private_key":"?([^",}]*).*/\1/')
  printf 'DEPLOYER_ADDR=%s\nPRIVATE_KEY=%s\n' "$addr" "$key" > .local/keys.env
  log "generated test key for $addr"
fi
load_keys
printf 'GENESIS_ALLOC=%s\n' "$DEPLOYER_ADDR" > .local/compose.env
