# Proof index

Every file here is produced by a script (`scripts/capture-proof.sh phase1|phase2`, `scripts/verify-destroyed.sh`), so it can be re-run. Account ids, keys and public endpoints are redacted.

## Phase 1: local (five nodes in Docker Compose)

| Artifact | What it proves |
|---|---|
| [tests/summary.txt](phase1-local/tests/summary.txt) | Every layer of `scripts/test-all.sh` passed |
| [tests/go-test.txt](phase1-local/tests/go-test.txt) | Go 1.23 unit tests: Snowball decision, proposer round-robin, mempool nonce ordering, build/verify gives the same block hash and state root |
| [tests/forge-test.txt](phase1-local/tests/forge-test.txt) | Foundry unit tests for both vaults and MulDiv (fork test skipped there, run separately below) |
| [tests/forge-fuzz.txt](phase1-local/tests/forge-fuzz.txt) | 10,000-run fuzzing: a deposit and full withdrawal never returns more than was put in; mulDiv bounds |
| [tests/forge-fork.txt](phase1-local/tests/forge-fork.txt) | Fork test against the running private chain: the deployed vaults hold real state and round in the vault's favour |
| [tests/integration-finality.txt](phase1-local/tests/integration-finality.txt) | Five-node integration test: 200 transfers finalise with identical hash and state root |
| [tests/integration-crash.txt](phase1-local/tests/integration-crash.txt) | Five-node integration test: crash and catch-up |
| [logs/peers.txt](phase1-local/logs/peers.txt) | libp2p: every node has 4 peers (static peers plus mDNS) and 4 gossip peers |
| [logs/finality.txt](phase1-local/logs/finality.txt) | Snowball finality on 200 transfers, mean finality per node in ms |
| [logs/state-roots.txt](phase1-local/logs/state-roots.txt) | go-ethereum EVM execution: same block hash and state root on all five nodes |
| [logs/crash-drill.txt](phase1-local/logs/crash-drill.txt) | Node 4 stopped, 100 transfers still finalise (its turns taken over in round 1), node 4 replays its Pebble blocks and catches up from peers |
| [logs/gas-diff.txt](phase1-local/logs/gas-diff.txt) | `forge snapshot --diff`: the optimised vault is cheaper in all 6 shared tests |
| [logs/halmos.txt](phase1-local/logs/halmos.txt) | Halmos: rounding never favours the caller (3 symbolic proofs) |
| [logs/slither.txt](phase1-local/logs/slither.txt) | Slither: no high, medium or low findings; one informational (intentional inline assembly) |
| [logs/snapshot.txt](phase1-local/logs/snapshot.txt) | Chain export (concatenated RLP) from node 1 |
| [logs/test-all.txt](phase1-local/logs/test-all.txt) | Full `test-all.sh` console output |
| [screenshots/01-grafana-peers.png](phase1-local/screenshots/01-grafana-peers.png) | Grafana: 4 peers and the same height on every node, finality, block gas, tx rate |
| [screenshots/02-grafana-finality.png](phase1-local/screenshots/02-grafana-finality.png) | Grafana: finality time p50 / p95 |
| [screenshots/03-cast-receipts.png](phase1-local/screenshots/03-cast-receipts.png) | `cast` receipts and the state-root comparison |
| [screenshots/04-gas-diff.png](phase1-local/screenshots/04-gas-diff.png) | Gas snapshot diff |
| [screenshots/05-ci.png](phase1-local/screenshots/05-ci.png) | GitHub Actions run on `main`: all jobs green |

## Phase 2: Azure Container Apps

(captured in Phase 2)

## Phase 3: destroy

(captured in Phase 3)
