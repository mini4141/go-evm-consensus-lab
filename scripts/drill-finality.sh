#!/usr/bin/env bash
# Headline part 1: 200 signed transfers with cast to node 1; every node ends on the same height and state root.
. "$(dirname "$0")/lib.sh"
load_keys
COUNT=${1:-200}; TARGET_MS=${FINALITY_TARGET_MS:-5000}
echo "== finality drill: $COUNT transfers, finality target ${TARGET_MS} ms"
before=$(status "${NODE_URLS[0]}" | field height)
RPC_URL=$CHAIN_RPC_FOR_TOOLS tools bash /scripts/in-tools/transfers.sh "$COUNT"
wait_same 30 1 2 3 4 5
after=$(status "${NODE_URLS[0]}" | field height)
echo "blocks finalised during the drill: $((after - before))"
echo "finality per node (last block ms, histogram count/sum):"
fail=0
for i in 1 2 3 4 5; do
  u=${NODE_URLS[$((i-1))]}; last=$(metric "$u" finality_last_ms); c=$(metric "$u" finality_ms_count); s=$(metric "$u" finality_ms_sum)
  avg=$(awk -v s="$s" -v c="$c" 'BEGIN{ if (c>0) printf "%.0f", s/c; else print 0 }')
  echo "  node$i last=${last}ms mean=${avg}ms over $c blocks"
  [ "${avg%.*}" -le "$TARGET_MS" ] || fail=1
done
[ $fail = 0 ] && echo "RESULT: PASS (identical roots, mean finality within ${TARGET_MS} ms)" || { echo "RESULT: FAIL"; exit 1; }
