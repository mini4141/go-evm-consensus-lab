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

## Phase 2: Azure Container Apps (southeastasia)

| Artifact | What it proves |
|---|---|
| [resources.txt](phase2-cloud/resources.txt) | What was deployed: VNet-integrated Container Apps environment, 5 node apps (internal HTTP ingress + internal TCP 4001 -> 400N for libp2p), Prometheus, Grafana, Caddy RPC, ACR, storage, Log Analytics |
| [logs/cloud-peers.txt](phase2-cloud/logs/cloud-peers.txt) | libp2p over Container Apps TCP ingress: every node has 4 peers and 4 gossip peers |
| [logs/cloud-finality.txt](phase2-cloud/logs/cloud-finality.txt) | 200 transfers with `cast` through the public RPC; same hash and state root on all five apps; mean finality 236-246 ms |
| [tests/cloud-integration-finality.txt](phase2-cloud/tests/cloud-integration-finality.txt) | Same run as a test report |
| [logs/cloud-crash-drill.txt](phase2-cloud/logs/cloud-crash-drill.txt) | node4's revision deactivated: 100 transfers finalise on the other four (37 of its turns taken over); reactivated with empty storage it syncs 662 blocks from peers to the same root |
| [logs/cloud-log-analytics.txt](phase2-cloud/logs/cloud-log-analytics.txt) | Log Analytics query of the node console logs: node4 started at height 0 and caught up 662 blocks in 2.9 s; proposer timeouts on the others |
| [tests/cloud-forge-fork.txt](phase2-cloud/tests/cloud-forge-fork.txt) | Fork test against the cloud chain's deployed vaults |
| [logs/cloud-snapshot.txt](phase2-cloud/logs/cloud-snapshot.txt) | Chain export uploaded to the Blob container `snapshots` |
| [screenshots/01-cloud-grafana-finality.png](phase2-cloud/screenshots/01-cloud-grafana-finality.png) | Grafana on Container Apps: 4 peers per node, heights in step, finality p50 about 200 ms |
| [screenshots/02-cloud-cast-receipts.png](phase2-cloud/screenshots/02-cloud-cast-receipts.png) | Cloud transfer receipts and state roots |
| [screenshots/03-cloud-crash-drill.png](phase2-cloud/screenshots/03-cloud-crash-drill.png) | Cloud crash drill |

## Phase 3: destroy

| Artifact | What it proves |
|---|---|
| [destroy.txt](phase3-destroy/destroy.txt) | `scripts/destroy.sh`: apps removed first, ACR and the snapshot container emptied, `terraform destroy` |
| [verify-destroyed.txt](phase3-destroy/verify-destroyed.txt) | `scripts/verify-destroyed.sh` exit 0: no resource group, environment, apps, VNet, registry, storage account, workspace or tagged resource left |

Cloud window: 2026-12-18 16:28:07Z (first resource) to 17:33:05Z (destroy finished), 65 minutes.
