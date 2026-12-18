#!/usr/bin/env bash
# Exports the chain from node1 (concatenated RLP, the `geth export` format), gzips it, and in the cloud
# uploads it to the Blob container `snapshots`. Prints height, size and sha256.
. "$(dirname "$0")/lib.sh"
mkdir -p .local/snapshots
h=$(status "${NODE_URLS[0]}" | field height)
f=.local/snapshots/chain-$h.rlp.gz
curl -s --max-time 120 "${NODE_URLS[0]}/export" | gzip -9 > "$f"
echo "snapshot height=$h file=$(basename "$f") bytes=$(wc -c < "$f") sha256=$(sha256sum "$f" | cut -d' ' -f1)"
if [ -n "${CLOUD_RPC:-}" ]; then
  . scripts/azure-env.sh
  SA=$(tf output -raw storage_account)
  az storage blob upload --subscription "$SUB" --account-name "$SA" --auth-mode key -c snapshots -n "$(basename "$f")" -f "$f" --overwrite -o none
  echo "uploaded to blob: $SA/snapshots/$(basename "$f")"
  az storage blob list --subscription "$SUB" --account-name "$SA" --auth-mode key -c snapshots \
    --query "[].{name:name, bytes:properties.contentLength, modified:properties.lastModified}" -o table
fi
