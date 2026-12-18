#!/usr/bin/env bash
# Headline part 2: stop node 4, send 100 transfers, finality continues on the other four;
# restart node 4 and show it replays its own blocks and catches up from peers to the same root.
. "$(dirname "$0")/lib.sh"
load_keys
echo "== crash drill"
# Locally node4 is a Compose service; in the cloud its Container Apps revision is deactivated
# (no replica, and its ephemeral /data is gone, so it must catch up entirely from peers).
stop_node4() {
  if [ -n "${CLOUD_RPC:-}" ]; then
    APP="/subscriptions/$SUB/resourceGroups/$RG/providers/Microsoft.App/containerApps/node4"
    REV=$(az rest --method get --url "$APP/revisions?api-version=2025-07-01" --query "value[?properties.active].name | [0]" -o tsv)
    az rest --method post --url "$APP/revisions/$REV/deactivate?api-version=2025-07-01" -o none
  else "${COMPOSE[@]}" stop node4; fi
}
start_node4() {
  if [ -n "${CLOUD_RPC:-}" ]; then az rest --method post --url "$APP/revisions/$REV/activate?api-version=2025-07-01" -o none
  else "${COMPOSE[@]}" start node4; fi
}
# Locally the container logs are read directly; in the cloud Log Analytics lags by minutes, so
# capture-proof.sh queries it afterwards and the drill reads node metrics instead.
node4_log() { if [ -z "${CLOUD_RPC:-}" ]; then docker logs evmlab-node4-1 --since 3m 2>&1; fi; }
node5_log() { if [ -z "${CLOUD_RPC:-}" ]; then docker logs evmlab-node5-1 --since 3m 2>&1; fi; }
[ -n "${CLOUD_RPC:-}" ] && . scripts/azure-env.sh
stop_node4
echo "node4 stopped at $(date -u +%T)"
timeouts() { local t=0 n v; for n in 1 2 3 5; do v=$(metric "${NODE_URLS[$((n-1))]}" proposer_timeouts_total); t=$((t + ${v%.*})); done; echo $t; }
t0=$(timeouts)
RPC_URL=$CHAIN_RPC_FOR_TOOLS tools bash /scripts/in-tools/transfers.sh 100
wait_same 30 1 2 3 5
t1=$(timeouts)
echo "proposer timeouts while node4 was down (its turns, taken over by the round-1 proposer): $((t1 - t0))"
node5_log | grep '"msg":"proposed"' | grep '"round":1' | tail -2 || true
echo "peers seen by node1 with node4 down: $(status "${NODE_URLS[0]}" | field peers)"
start_node4
echo "node4 restarted at $(date -u +%T)"
for _ in $(seq 180); do [ -n "$(status "${NODE_URLS[3]}" | field height)" ] && break; sleep 2; done
sleep 3
wait_same 120 1 2 3 4 5 || { echo "RESULT: FAIL (node4 did not catch up)"; exit 1; }
echo "node4 log after restart:"
node4_log | grep -E '"msg":"(replayed local chain|caught up from peer|node started)"' | tail -4 || true
echo "node4 metrics: height=$(metric "${NODE_URLS[3]}" height) synced_blocks_total=$(metric "${NODE_URLS[3]}" synced_blocks_total) peers=$(metric "${NODE_URLS[3]}" peers)"
echo "RESULT: PASS (finality continued with node4 down; node4 caught up to the same state root)"
