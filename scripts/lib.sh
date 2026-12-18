#!/usr/bin/env bash
# Shared helpers for every script: run from the repo root, strict mode, tools image, RPC helpers.
# shellcheck disable=SC2034  # variables are used by the scripts that source this file
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
export MSYS_NO_PATHCONV=1
TOOLS_IMAGE=evmlab/tools:dev
COMPOSE=(docker compose -f deploy/docker-compose.yml --env-file .local/compose.env)
NET=evmlab_default

log() { printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*" >&2; }
winpath() { cygpath -m "$1" 2>/dev/null || echo "$1"; }

# tools <cmd...>: run inside the contract toolchain image with contracts/ mounted, on the chain network when it exists.
tools() {
  local net=()
  docker network inspect "$NET" >/dev/null 2>&1 && net=(--network "$NET")
  docker run --rm "${net[@]}" -v "$(winpath "$ROOT/contracts"):/work" -v "$(winpath "$ROOT/scripts"):/scripts:ro" \
    -e CHAIN_RPC -e VAULT_NAIVE -e VAULT_OPTIMIZED -e VAULT_IMPL -e PRIVATE_KEY -e RPC_URL -e FOUNDRY_FUZZ_RUNS \
    "$TOOLS_IMAGE" "$@"
}
ensure_tools() { docker image inspect "$TOOLS_IMAGE" >/dev/null 2>&1 || docker build -q -t "$TOOLS_IMAGE" --label project=go-evm-consensus-lab tools >/dev/null; }

# Node endpoints: locally node N is on host port 18544+N; in the cloud (CLOUD_RPC set) the public
# Caddy app serves node1 at / and node N at /nodeN.
if [ -n "${CLOUD_RPC:-}" ]; then
  NODE_URLS=("$CLOUD_RPC" "$CLOUD_RPC/node2" "$CLOUD_RPC/node3" "$CLOUD_RPC/node4" "$CLOUD_RPC/node5")
  CHAIN_RPC_FOR_TOOLS=$CLOUD_RPC
else
  NODE_URLS=(http://127.0.0.1:18545 http://127.0.0.1:18546 http://127.0.0.1:18547 http://127.0.0.1:18548 http://127.0.0.1:18549)
  CHAIN_RPC_FOR_TOOLS=http://node1:8545
fi
status() { curl -s --max-time 5 "$1/status"; }
field() { sed -E "s/.*\"$1\":\"?([^,\"}]*)\"?.*/\1/"; }

load_keys() { set -a; . .local/keys.env; set +a; }

# rpc <url> <method> <params-json>
rpc() { curl -s --max-time 5 -H 'Content-Type: application/json' -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":$3}" "$1"; }

# compare_nodes <indexes...>: prints head, then hash and state root of every given node at the lowest common height.
# Returns non-zero unless all of them agree.
compare_nodes() {
  local min=999999999 h heads=() n
  for n in "$@"; do h=$(status "${NODE_URLS[$((n-1))]}" | field height); heads+=("node$n=$h"); [ "$h" -lt "$min" ] && min=$h; done
  echo "heads: ${heads[*]} -> comparing at height $min"
  local first="" ok=0 line
  for n in "$@"; do
    line=$(rpc "${NODE_URLS[$((n-1))]}" eth_getBlockByNumber "[\"$(printf '0x%x' "$min")\",false]")
    local hash root
    hash=$(echo "$line" | grep -oE '"hash":"0x[0-9a-f]+"' | head -1 | cut -d'"' -f4)
    root=$(echo "$line" | grep -oE '"stateRoot":"0x[0-9a-f]+"' | cut -d'"' -f4)
    echo "  node$n height $min hash $hash stateRoot $root"
    [ -z "$first" ] && first="$hash$root"; [ "$first" = "$hash$root" ] || ok=1
  done
  [ $ok = 0 ] && echo "  => identical on nodes $*" || echo "  => MISMATCH"
  return $ok
}

# wait_same <timeout-s> <indexes...>: waits until the nodes agree at a common height.
wait_same() { local t=$1; shift; for _ in $(seq "$t"); do compare_nodes "$@" >/dev/null 2>&1 && break; sleep 1; done; compare_nodes "$@"; }

metric() { curl -s --max-time 5 "$1/metrics" | grep -E "^$2[ {]" | awk '{print $2}' | head -1; }
