#!/usr/bin/env bash
# Phase 2: platform (stage 1), images to ACR, apps (stage 2), contracts with forge script, then the drills.
. "$(dirname "$0")/lib.sh"
. scripts/azure-env.sh
bash scripts/gen-keys.sh; load_keys; ensure_tools
TAG=${IMAGE_TAG:-v1}
mkdir -p .local
[ -f .local/cloud-start.txt ] || date -u +%FT%TZ > .local/cloud-start.txt
log "cloud window started $(cat .local/cloud-start.txt)"

log "stage 1: resource group, VNet, Log Analytics, ACR, storage, Container Apps environment"
tf init -input=false >/dev/null
tf apply -input=false -auto-approve -var deploy_apps=false | tail -3
ACR=$(tf output -raw acr_name); LOGIN=$(tf output -raw acr_login_server)

log "build and push images to $LOGIN"
az acr login --subscription "$SUB" -n "$ACR" >/dev/null
for img in node:node prometheus:deploy/prometheus grafana:deploy/grafana rpc:deploy/rpc; do
  name=${img%%:*}; ctx=${img#*:}
  docker build -q -t "$LOGIN/evmlab/$name:$TAG" --label project=go-evm-consensus-lab "$ctx" >/dev/null
  docker push -q "$LOGIN/evmlab/$name:$TAG" >/dev/null
  log "  pushed evmlab/$name:$TAG"
done

log "stage 2: five node apps, Prometheus, Grafana, public RPC"
tf apply -input=false -auto-approve -var deploy_apps=true -var image_tag="$TAG" -var genesis_alloc="$DEPLOYER_ADDR" | tail -3
CLOUD_RPC=$(tf output -raw rpc_url); GRAFANA=$(tf output -raw grafana_url)
printf 'CLOUD_RPC=%s\nGRAFANA_URL=%s\n' "$CLOUD_RPC" "$GRAFANA" > .local/cloud.env
export CLOUD_RPC
. scripts/lib.sh   # re-read node URLs for the cloud

log "waiting for every node to see 4 peers"
for _ in $(seq 90); do
  ok=0; for u in "${NODE_URLS[@]}"; do [ "$(status "$u" | field peers)" = 4 ] && ok=$((ok+1)); done
  [ $ok = 5 ] && break; sleep 5
done
for u in "${NODE_URLS[@]}"; do status "$u"; echo; done

log "deploy contracts with forge script to the public RPC"
RPC_URL=$CLOUD_RPC bash scripts/seed.sh
log "deployed: RPC $CLOUD_RPC  Grafana $GRAFANA"
