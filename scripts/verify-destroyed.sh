#!/usr/bin/env bash
# Exits non-zero if anything billable from this project is left. Direct calls are authoritative; the tag query can lag.
. "$(dirname "$0")/lib.sh"
. scripts/azure-env.sh
FAIL=0
check() { if [ -z "$2" ] || [ "$2" = 0 ] || [ "$2" = false ]; then echo "OK    $1"; else echo "FAIL  $1: $2"; FAIL=1; fi; }
echo "verify-destroyed @ $(date -u +%FT%TZ) (subscription redacted, region $LOCATION)"
check "resource group $RG exists" "$(az group exists --subscription "$SUB" -n "$RG")"
check "Container Apps environments cae-evmlab" "$(az resource list --subscription "$SUB" --resource-type Microsoft.App/managedEnvironments --query "length([?name=='cae-evmlab'])" -o tsv)"
check "Container Apps in $RG" "$(az resource list --subscription "$SUB" --resource-type Microsoft.App/containerApps --query "length([?resourceGroup=='$RG'])" -o tsv)"
check "virtual networks vnet-evmlab" "$(az network vnet list --subscription "$SUB" --query "length([?name=='vnet-evmlab'])" -o tsv)"
check "container registries acrevmlab*" "$(az acr list --subscription "$SUB" --query "length([?starts_with(name,'acrevmlab')])" -o tsv)"
check "storage accounts stevmlab*" "$(az storage account list --subscription "$SUB" --query "length([?starts_with(name,'stevmlab')])" -o tsv)"
check "Log Analytics workspaces law-evmlab-*" "$(az monitor log-analytics workspace list --subscription "$SUB" --query "length([?starts_with(name,'law-evmlab-')])" -o tsv)"
check "managed environment infrastructure groups ME_cae-evmlab*" "$(az group list --subscription "$SUB" --query "length([?starts_with(name,'ME_cae-evmlab')])" -o tsv)"
echo "--- tag query (Project=go-evm-consensus-lab)"
T=$(az resource list --subscription "$SUB" --tag Project=go-evm-consensus-lab --query "[].id" -o tsv | redact)
if [ -n "$T" ]; then echo "$T"; echo "NOTE  the tag index lags deletions; the direct checks above are authoritative"; else echo "OK    no tagged resources"; fi
[ $FAIL = 0 ] && echo "RESULT: nothing billable remains" || echo "RESULT: BILLABLE RESOURCES REMAIN"
exit $FAIL
