#!/usr/bin/env bash
# Phase 3: idempotent. Scales the node apps down, empties ACR and the snapshot container, then destroys
# everything Terraform created (falls back to deleting the resource group).
. "$(dirname "$0")/lib.sh"
. scripts/azure-env.sh
if [ "$(az group exists --subscription "$SUB" -n "$RG")" != true ]; then log "resource group $RG does not exist: nothing to do"; exit 0; fi
tf init -input=false >/dev/null
log "remove the apps first (node apps to 0): terraform apply -var deploy_apps=false"
tf apply -input=false -auto-approve -var deploy_apps=false | tail -1 || true
ACR=$(az acr list --subscription "$SUB" -g "$RG" --query "[0].name" -o tsv 2>/dev/null || true)
if [ -n "$ACR" ]; then
  log "empty ACR $ACR"
  for r in $(az acr repository list --subscription "$SUB" -n "$ACR" -o tsv 2>/dev/null); do
    az acr repository delete --subscription "$SUB" -n "$ACR" --repository "$r" --yes -o none || true
  done
fi
SA=$(az storage account list --subscription "$SUB" -g "$RG" --query "[0].name" -o tsv 2>/dev/null || true)
if [ -n "$SA" ]; then
  log "empty storage container snapshots in $SA"
  az storage blob delete-batch --subscription "$SUB" --account-name "$SA" --auth-mode key -s snapshots -o none 2>/dev/null || true
fi
log "terraform destroy"
if ! tf destroy -input=false -auto-approve -var deploy_apps=true | tail -3; then
  log "terraform destroy failed: deleting the resource group directly"
  az group delete --subscription "$SUB" -n "$RG" --yes
fi
date -u +%FT%TZ > .local/cloud-end.txt
log "destroy finished $(cat .local/cloud-end.txt)"
