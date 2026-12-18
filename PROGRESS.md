# Progress

Cloud window start: 2026-12-18T16:28:07Z (first resource created by scripts/deploy.sh; limit 2 h)

## Baseline (operation 4, 2026-12-18)

- Free space on C: 43.6 GB.
- `docker system df`: 3 images (2.84 GB), 3 containers, 10 local volumes (668 MB), build cache 0 B.
- Containers at baseline: `roblox-trend-analytics-postgres-1`, `casebook-embeddings`, `casebook-vector-db` (not this project's; left alone).
- Networks at baseline: bridge, host, none, kind, `casebook_default`, `roblox-trend-analytics_default`. No kind clusters.
- Host Go caches (`~/go/pkg/mod`, `%LOCALAPPDATA%\go-build`) and npm cache are not used: Go runs with repo-local or Docker-volume caches, npm with `--cache .local/npm-cache`.
- Everything this project creates is labelled `project=go-evm-consensus-lab` or named `evmlab*`.

## Coverage matrix (SPECS §2)

- [x] Go node and protocol engineering: `node/` -> `tests/go-test.txt`
- [x] P2P networking: `node/p2p` (libp2p, gossipsub) -> `logs/peers.txt`
- [x] Consensus protocols: `node/consensus` (Snowball sampling) -> `logs/finality.txt`
- [x] EVM execution: `node/exec` (go-ethereum `core/vm`) -> `logs/state-roots.txt`
- [x] Large codebase reading: `docs/geth-notes.md`
- [x] Open-source quality: `CONTRIBUTING.md`, PR template, CI checks -> `screenshots/05-ci.png`
- [x] Reliability, crash and catch-up: `scripts/drill-node-crash.sh` -> `logs/crash-drill.txt`
- [x] Expert Solidity, contract architecture: `contracts/src/` -> `tests/forge-test.txt`
- [x] Gas and bytecode optimisation: `VaultOptimized.sol`, Yul routine -> `logs/gas-diff.txt`
- [x] Fixed-point maths, rounding, precision loss: `contracts/src/MulDiv.sol` -> `logs/halmos.txt`
- [x] Security-first testing, real chain state: fuzz tests, fork test against the private chain -> `tests/forge-fuzz.txt`
- [x] Formal and static analysis: Halmos, Slither -> `logs/slither.txt`
- [x] Observability: Prometheus, Grafana -> `screenshots/02-grafana-finality.png`

## Phase 1: Local (SPECS §9)

- [x] `tests/`: go-test, forge-test, forge-fuzz
- [x] `logs/`: peers, finality, state-roots, crash-drill, gas-diff, halmos, slither
- [x] `screenshots/01-grafana-peers.png`, `02-grafana-finality.png`, `03-cast-receipts.png`, `04-gas-diff.png`, `05-ci.png`
- [x] `scripts/test-all.sh` green, CI green on `main`, proof index complete

Phase 1 done 2026-12-18: all 9 layers green (`proof/phase1-local/tests/summary.txt`), CI green on `main`.

## Phase 2: Cloud, Azure (SPECS §10)

- [x] `screenshots/01-cloud-grafana-finality.png`
- [x] `logs/cloud-finality.txt`, `logs/cloud-crash-drill.txt`, `resources.txt`

Phase 2 done: cloud finality drill PASS (mean 236-246 ms), crash drill PASS (node4 revision off, 37 turns taken over, then 662 blocks synced from peers), fork test PASS, snapshot in Blob, Log Analytics query.

## Phase 3: Destroy (SPECS §11)

- [x] `destroy.sh` scales apps to 0, empties ACR and the snapshot container, deletes the resource group
- [x] `verify-destroyed.sh` exits 0 -> `proof/phase3-destroy/verify-destroyed.txt`

Phase 3 done: destroy finished 2026-12-18T17:33:05Z (cloud window 65 min), `verify-destroyed.sh` exit 0.

## Phase 4: Write-up

- [x] `docs/PORTFOLIO.md`, `README.md`, `proof/README.md`, `docs/AI_USAGE.md`

## Disk check

- After cleanup and compaction (`docker_data.vhdx` 15.46 GB -> 7.33 GB): free 42.64 GB vs baseline 43.6 GB, within 2 GB: PASS. Docker back to baseline (3 images, 10 volumes, 0 B build cache).
