#!/usr/bin/env bash
# Runs every local test layer and writes reports to $OUT (default proof/phase1-local/tests):
# Go unit tests (Go 1.23 container), forge unit + fuzz (10,000 runs), gas snapshot diff, Halmos, Slither,
# the fork test against the running chain, and the five-node finality and crash drills.
. "$(dirname "$0")/lib.sh"
OUT=${OUT:-proof/phase1-local/tests}; LOGS=${LOGS:-proof/phase1-local/logs}
mkdir -p "$OUT" "$LOGS"
for v in evmlab_gomod evmlab_gocache; do docker volume create --label project=go-evm-consensus-lab "$v" >/dev/null; done
ensure_tools
fail=0
layer() { local name=$1; shift; log "layer: $name"; if "$@"; then echo "PASS  $name" >> "$OUT/summary.txt"; else echo "FAIL  $name" >> "$OUT/summary.txt"; fail=1; fi; }
: > "$OUT/summary.txt"

go_test() {
  # Module and build caches live in labelled Docker volumes (bind mounts on Windows are too slow for Go).
  docker run --rm -v "$(winpath "$ROOT/node"):/src" -v evmlab_gomod:/go/pkg/mod -v evmlab_gocache:/root/.cache/go-build \
    -w /src golang:1.23-bookworm \
    sh -c 'go version && go vet ./... && go test -count=1 -v ./...' 2>&1 | tee "$OUT/go-test.txt" | tail -3
  grep -q '^FAIL' "$OUT/go-test.txt" && return 1; grep -q '^ok' "$OUT/go-test.txt"
}
forge_unit() {
  tools sh -c 'FOUNDRY_CACHE_PATH=/tmp/c FOUNDRY_OUT=/tmp/o forge test --no-match-test testFuzz -vv 2>&1' | grep -vE '^\s+(│|╰|=)|warning\[|help:|^ *[0-9]+ \|' \
    | tee "$OUT/forge-test.txt" | tail -2
  grep -q ', 0 failed' "$OUT/forge-test.txt"
}
forge_fuzz() {
  tools sh -c 'FOUNDRY_CACHE_PATH=/tmp/c FOUNDRY_OUT=/tmp/o FOUNDRY_FUZZ_RUNS=10000 forge test --match-test testFuzz -vv 2>&1' \
    | grep -vE '^\s+(│|╰|=)|warning\[|help:|^ *[0-9]+ \|' | tee "$OUT/forge-fuzz.txt" | tail -2
  grep -q 'runs: 10000' "$OUT/forge-fuzz.txt" && grep -q ', 0 failed' "$OUT/forge-fuzz.txt"
}
gas_diff() { tools bash /scripts/in-tools/gas-diff.sh > "$LOGS/gas-diff.txt" 2>&1; tail -1 "$LOGS/gas-diff.txt"; grep -q '↑ 0' "$LOGS/gas-diff.txt"; }
halmos_run() {
  tools sh -c 'cp -r /work /tmp/w && cd /tmp/w && rm -rf out cache && halmos --match-contract "^MulDivSymbolic$" 2>&1' \
    | sed 's/\x1b\[[0-9;]*m//g' | grep -vE '^\s+(│|╰|=)|warning\[|help:|^ *[0-9]+ \||^\s*$' | tee "$LOGS/halmos.txt" | tail -1
  grep -q '0 failed' "$LOGS/halmos.txt"
}
slither_run() {
  tools sh -c 'cp -r /work /tmp/w && cd /tmp/w && rm -rf out cache && slither . --filter-paths "lib/|test/|script/" --exclude-informational --exclude-low --fail-high 2>&1; echo "exit=$?"; echo "--- informational and low (not failing):"; slither . --filter-paths "lib/|test/|script/" 2>&1 | grep -E "^Detector:|uses assembly|analyzed"' \
    | grep -vE "running|^\s*$" | tee "$LOGS/slither.txt" | tail -1
  grep -q '^exit=0' "$LOGS/slither.txt"
}
chain_up() { status "${NODE_URLS[0]}" >/dev/null 2>&1 || bash scripts/dev-up.sh; }
fork_test() {
  set -a; . .local/contracts.env; set +a
  CHAIN_RPC=http://node1:8545 VAULT_NAIVE=$VAULT_NAIVE VAULT_OPTIMIZED=$VAULT_OPTIMIZED tools sh -c \
    'FOUNDRY_CACHE_PATH=/tmp/c FOUNDRY_OUT=/tmp/o forge test --match-contract ChainForkTest -vv 2>&1' \
    | grep -vE '^\s+(│|╰|=)|warning\[|help:|^ *[0-9]+ \|' | tee "$OUT/forge-fork.txt" | tail -1
  grep -q '1 passed' "$OUT/forge-fork.txt"
}
drill_finality() { bash scripts/drill-finality.sh 200 2>&1 | tee "$OUT/integration-finality.txt" | tail -1; grep -q 'RESULT: PASS' "$OUT/integration-finality.txt"; }
drill_crash() { bash scripts/drill-node-crash.sh 2>&1 | tee "$OUT/integration-crash.txt" | tail -1; grep -q 'RESULT: PASS' "$OUT/integration-crash.txt"; }

layer "go unit tests (Go 1.23)" go_test
layer "forge unit tests" forge_unit
layer "forge fuzz (10,000 runs)" forge_fuzz
layer "gas snapshot diff" gas_diff
layer "halmos symbolic" halmos_run
layer "slither (no high findings)" slither_run
if [ "${SKIP_CHAIN:-}" != 1 ]; then
  chain_up
  layer "fork test against the running chain" fork_test
  layer "five-node finality drill" drill_finality
  layer "five-node crash drill" drill_crash
fi
cat "$OUT/summary.txt"
exit $fail
