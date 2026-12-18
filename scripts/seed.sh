#!/usr/bin/env bash
# Deploys the token and both vaults with `forge script` and records their addresses in .local/contracts.env.
. "$(dirname "$0")/lib.sh"
load_keys
RPC=${RPC_URL:-$CHAIN_RPC_FOR_TOOLS}
log "forge script Deploy -> $RPC"
tools sh -c "FOUNDRY_BROADCAST=/tmp/broadcast FOUNDRY_CACHE_PATH=/tmp/cache forge script script/Deploy.s.sol:Deploy --rpc-url $RPC --private-key \$PRIVATE_KEY --broadcast --slow 2>&1" | tee .local/deploy.log \
  | grep -vE '^\s*$' | sed -E 's/(0x[0-9a-fA-F]{64})/<redacted-64-hex>/g' | tail -25
grep -E '^\s+(TOKEN|VAULT_NAIVE|VAULT_OPTIMIZED) ' .local/deploy.log | awk '{print $1"="$2}' > .local/contracts.env
cat .local/contracts.env
