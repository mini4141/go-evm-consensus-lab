#!/usr/bin/env bash
# Runs inside the tools image: snapshot the naive vault, then diff the optimised one against it.
set -euo pipefail
export FOUNDRY_CACHE_PATH=/tmp/cache FOUNDRY_OUT=/tmp/out
SNAP=(forge snapshot --match-contract VaultTest --no-match-test testFuzz)
VAULT_IMPL=naive "${SNAP[@]}" --snap /tmp/naive.snap >/dev/null
VAULT_IMPL=optimized "${SNAP[@]}" --snap /tmp/optimized.snap >/dev/null
echo "# forge snapshot --diff (baseline: Vault naive, current: VaultOptimized; same test names)"
VAULT_IMPL=optimized "${SNAP[@]}" --diff /tmp/naive.snap 2>&1 | grep -vE '^\s*$|Compil|No files changed|^Ran |Suite result|\[PASS\]|^\s+(│|╰|=|help)|warning\[|^ *[0-9]+ \|' || true
echo
echo "# side by side"
printf '%-40s %12s %12s %9s\n' test naive optimized saved
join <(sed -E 's/^VaultTest:([^ ]+) \(gas: ([0-9]+)\)/\1 \2/' /tmp/naive.snap | sort) \
     <(sed -E 's/^VaultTest:([^ ]+) \(gas: ([0-9]+)\)/\1 \2/' /tmp/optimized.snap | sort) \
  | awk '{ printf "%-40s %12d %12d %8.1f%%\n", $1, $2, $3, ($2-$3)*100/$2; n+=$2; o+=$3 } END { printf "%-40s %12d %12d %8.1f%%\n", "TOTAL", n, o, (n-o)*100/n }'
cp /tmp/optimized.snap /work/.gas-snapshot
