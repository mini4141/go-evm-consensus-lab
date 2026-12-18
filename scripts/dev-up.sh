#!/usr/bin/env bash
# Starts five nodes, Prometheus and Grafana, waits until every node sees four peers, then seeds the contracts.
. "$(dirname "$0")/lib.sh"
bash scripts/gen-keys.sh
ensure_tools
"${COMPOSE[@]}" up -d --build --wait
log "waiting for 4 peers on every node"
for _ in $(seq 60); do
  ok=0; for u in "${NODE_URLS[@]}"; do [ "$(status "$u" | field peers)" = 4 ] && ok=$((ok+1)); done
  [ $ok = 5 ] && break; sleep 2
done
for u in "${NODE_URLS[@]}"; do status "$u"; echo; done
[ "${SKIP_SEED:-}" = 1 ] || bash scripts/seed.sh
log "up: RPC http://127.0.0.1:18545  Grafana http://127.0.0.1:13000  Prometheus http://127.0.0.1:19090"
