#!/usr/bin/env bash
# Runs inside the tools image: sends COUNT signed transfers with cast (even nonces legacy, odd EIP-1559)
# and waits for every receipt. Prints one line per tx and a summary.
set -euo pipefail
COUNT=${1:?count}; RPC=${RPC_URL:?}
FROM=$(cast wallet address --private-key "$PRIVATE_KEY")
NONCE=$(cast nonce "$FROM" --block pending --rpc-url "$RPC")
echo "sender $FROM, starting nonce $NONCE, $COUNT transfers via $RPC"
start=$(date +%s%3N)
: > /tmp/hashes
for i in $(seq 0 $((COUNT - 1))); do
  n=$((NONCE + i)); to=$(printf '0x%040x' $((0xbeef0000 + i)))
  if [ $((n % 2)) = 0 ]; then fee=(--legacy --gas-price 2gwei); else fee=(--gas-price 3gwei --priority-gas-price 1gwei); fi
  cast send --async --private-key "$PRIVATE_KEY" --rpc-url "$RPC" --chain 424242 --nonce "$n" --gas-limit 21000 \
    "${fee[@]}" --value "$((i + 1))gwei" "$to" >> /tmp/hashes
done
sent=$(date +%s%3N)
echo "submitted $COUNT txs in $((sent - start)) ms"
ok=0; i=0
while read -r h; do
  st=$(cast receipt "$h" status --rpc-url "$RPC" --confirmations 1 2>/dev/null || echo "missing")
  bn=$(cast receipt "$h" blockNumber --rpc-url "$RPC" 2>/dev/null || echo "-")
  case "$st" in 1|true|"1 (success)") ok=$((ok + 1)) ;; esac
  [ $i -lt 3 ] || [ $i -ge $((COUNT - 2)) ] && echo "tx $i $h block $bn status $st"
  i=$((i + 1))
done < /tmp/hashes
done_ms=$(date +%s%3N)
echo "receipts: $ok/$COUNT successful (receipt checks took $((done_ms - sent)) ms)"
[ "$ok" = "$COUNT" ]
