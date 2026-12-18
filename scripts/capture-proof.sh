#!/usr/bin/env bash
# capture-proof.sh phase1|phase2: runs the tests and drills and saves tests, logs and screenshots under proof/.
# phase1 needs the local Compose chain (started if missing); phase2 runs against Azure after scripts/deploy.sh.
. "$(dirname "$0")/lib.sh"
PHASE=${1:?phase1|phase2}
case $PHASE in phase1) DIR=proof/phase1-local ;; phase2) DIR=proof/phase2-cloud ;; *) echo "unknown phase"; exit 2 ;; esac
mkdir -p "$DIR"/{logs,tests,screenshots}
L=$DIR/logs T=$DIR/tests S=$DIR/screenshots
redact_hex() { sed -E 's/(PRIVATE_KEY=)[^ ]+/\1<redacted>/g'; }

peers_log() {
  echo "# /status of every node (peers = connected validator peers over libp2p)"
  for u in "${NODE_URLS[@]}"; do status "$u"; echo; done
  echo; echo "# metrics: peers per node"
  for i in 1 2 3 4 5; do echo "node$i peers=$(metric "${NODE_URLS[$((i-1))]}" peers)"; done
}

if [ "$PHASE" = phase1 ]; then
  # SKIP_TESTS=1 reuses a test-all run that already wrote into proof/phase1-local (its log in .local/test-all.log).
  if [ "${SKIP_TESTS:-}" = 1 ]; then cp .local/test-all.log "$L/test-all.txt"; else OUT=$T LOGS=$L bash scripts/test-all.sh 2>&1 | tee "$L/test-all.txt"; fi
  { peers_log; echo; echo "# libp2p log lines (node1)"; docker logs evmlab-node1-1 2>&1 | grep -E '"msg":"(p2p up|peer connected|mdns peer connected)"' | head -12; } > "$L/peers.txt"
  cp "$T/integration-finality.txt" "$L/finality.txt"
  cp "$T/integration-crash.txt" "$L/crash-drill.txt"
  { echo "# state roots after the finality drill"; sed -n '/^heads:/,/=>/p' "$T/integration-finality.txt";
    echo; echo "# state roots now"; compare_nodes 1 2 3 4 5; } > "$L/state-roots.txt"
  bash scripts/snapshot.sh > "$L/snapshot.txt" 2>&1
  "${COMPOSE[@]}" ps --format '{{.Service}}\t{{.Image}}\t{{.Status}}' > "$L/compose-ps.txt"
  GRAFANA=http://127.0.0.1:13000
  CI_URL=$(gh run list -R mini4141/go-evm-consensus-lab -b main -L 1 --json url -q '.[0].url' 2>/dev/null || true)
  cat > .local/shots.json <<JSON
[
 {"name":"01-grafana-peers","url":"$GRAFANA/d/chain/evm-consensus-lab?orgId=1&from=now-10m&to=now&kiosk","wait":8000,"viewportOnly":true},
 {"name":"02-grafana-finality","url":"$GRAFANA/d/chain/evm-consensus-lab?orgId=1&from=now-10m&to=now&viewPanel=panel-3&kiosk","wait":6000},
 {"name":"03-cast-receipts","text":"$(winpath "$ROOT")/$L/finality.txt","title":"scripts/drill-finality.sh: 200 signed transfers with cast, receipts and state roots on all five nodes"},
 {"name":"04-gas-diff","text":"$(winpath "$ROOT")/$L/gas-diff.txt","title":"forge snapshot --diff: VaultOptimized vs Vault (same tests)"}
 $( [ -n "$CI_URL" ] && echo ",{\"name\":\"05-ci\",\"url\":\"$CI_URL\",\"wait\":3000}" )
]
JSON
else
  [ -n "${CLOUD_RPC:-}" ] || { set -a; . .local/cloud.env; set +a; export CLOUD_RPC; . scripts/lib.sh; }
  . scripts/azure-env.sh
  { echo "# cloud RPC: <public Container Apps FQDN, redacted>"; peers_log; } | sed -E "s#https://[a-z0-9.-]+azurecontainerapps.io#<rpc>#g" > "$L/cloud-peers.txt"
  if [ "${SKIP_FINALITY:-}" != 1 ]; then
    bash scripts/drill-finality.sh 200 2>&1 | tee "$T/cloud-integration-finality.txt" | tail -1
    cp "$T/cloud-integration-finality.txt" "$L/cloud-finality.txt"
  fi
  bash scripts/drill-node-crash.sh 2>&1 | tee "$L/cloud-crash-drill.txt" | tail -1
  set -a; . .local/contracts.env; set +a
  CHAIN_RPC=$CLOUD_RPC VAULT_NAIVE=$VAULT_NAIVE VAULT_OPTIMIZED=$VAULT_OPTIMIZED tools sh -c \
    'FOUNDRY_CACHE_PATH=/tmp/c FOUNDRY_OUT=/tmp/o forge test --match-contract ChainForkTest -vv 2>&1' \
    | grep -vE '^\s+(│|╰|=)|warning\[|help:|^ *[0-9]+ \|' | sed -E "s#https://[a-z0-9.-]+azurecontainerapps.io#<rpc>#g" > "$T/cloud-forge-fork.txt"
  bash scripts/snapshot.sh 2>&1 | grep -vE '^(WARNING|There are no|It is recommended|You also can|For more information|In addition|Alive)|^\s*$' | sed -E "s#https://[a-z0-9.-]+azurecontainerapps.io#<rpc>#g" > "$L/cloud-snapshot.txt"
  {
    echo "# terraform output"; tf output | sed -E "s#https://[a-z0-9.-]+azurecontainerapps.io#https://<redacted>.azurecontainerapps.io#g"
    echo; echo "# az resource list -g $RG"
    az resource list --subscription "$SUB" -g "$RG" --query "[].{name:name, type:type, location:location}" -o table
    echo; echo "# container apps: ingress and additional TCP port mappings"
    az resource list --subscription "$SUB" -g "$RG" --resource-type Microsoft.App/containerApps --query "[].id" -o tsv | while read -r id; do
      az rest --method get --url "$id?api-version=2025-07-01" --query "{app:name, cpu:properties.template.containers[0].resources.cpu, memory:properties.template.containers[0].resources.memory, external:properties.configuration.ingress.external, targetPort:properties.configuration.ingress.targetPort, tcp:properties.configuration.ingress.additionalPortMappings}" -o json | tr -d '\n '; echo
    done
  } 2>&1 | redact > "$DIR/resources.txt"
  log "Log Analytics: node logs (ContainerAppConsoleLogs, ingestion lags a few minutes)"
  WS=$(az monitor log-analytics workspace show --subscription "$SUB" -g "$RG" -n "$(tf output -raw log_analytics_workspace)" --query customerId -o tsv)
  Q="ContainerAppConsoleLogs_CL | where Log_s has 'caught up from peer' or Log_s has 'proposer timeout' or Log_s has 'node started' | project TimeGenerated, ContainerAppName_s, Log_s | order by TimeGenerated desc | take 20"
  # Query API through `az rest` (the `log-analytics` CLI extension is not installed).
  body=$(printf '{"query": "%s"}' "$Q")
  for _ in $(seq 12); do
    az rest --method post --resource https://api.loganalytics.io --url "https://api.loganalytics.io/v1/workspaces/$WS/query" \
      --body "$body" --query "tables[0].rows" -o tsv > "$L/cloud-log-analytics.txt" 2>&1 && grep -q 'caught up' "$L/cloud-log-analytics.txt" && break
    sleep 30
  done
  sed -i '1i # Log Analytics (ContainerAppConsoleLogs_CL): TimeGenerated, app, node log line' "$L/cloud-log-analytics.txt"
  GRAFANA=$(grep GRAFANA_URL .local/cloud.env | cut -d= -f2-)
  cat > .local/shots.json <<JSON
[
 {"name":"01-cloud-grafana-finality","url":"$GRAFANA/d/chain/evm-consensus-lab?orgId=1&from=now-30m&to=now&kiosk","wait":10000,"viewportOnly":true},
 {"name":"02-cloud-cast-receipts","text":"$(winpath "$ROOT")/$L/cloud-finality.txt","title":"Azure Container Apps: 200 signed transfers with cast, same state root on all five nodes"},
 {"name":"03-cloud-crash-drill","text":"$(winpath "$ROOT")/$L/cloud-crash-drill.txt","title":"Azure Container Apps: node4 revision deactivated, finality continues, node4 catches up from peers"}
]
JSON
fi

log "screenshots"
(cd scripts/shots && [ -d node_modules ] || npm install --no-audit --no-fund --cache "$(winpath "$ROOT/.local/npm-cache")" >/dev/null)
(cd scripts/shots && node shots.mjs "$(winpath "$ROOT/$S")" "$(winpath "$ROOT/.local/shots.json")")
log "proof captured in $DIR"
