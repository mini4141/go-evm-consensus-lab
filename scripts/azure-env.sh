#!/usr/bin/env bash
# Azure context for deploy/destroy/verify: subscription from `az account show`, passed explicitly everywhere.
SUB=$(az account show --query id -o tsv 2>/dev/null) || true
if [ -z "${SUB:-}" ]; then echo "az account show failed: run 'az login' first" >&2; exit 1; fi
export SUB RG=rg-go-evm-consensus-lab LOCATION=southeastasia
export TF_IN_AUTOMATION=1 TF_VAR_subscription_id="$SUB"
tf() { terraform -chdir=infra "$@"; }
redact() { sed -E "s/$SUB/<subscription>/g; s#/subscriptions/[0-9a-f-]{36}#/subscriptions/<subscription>#g"; }
