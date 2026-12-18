# Progress

Cloud window start: (written when the first cloud resource is created)

## Baseline (operation 4, 2026-12-18)

- Free space on C: 43.6 GB.
- `docker system df`: 3 images (2.84 GB), 3 containers, 10 local volumes (668 MB), build cache 0 B.
- Containers at baseline: `roblox-trend-analytics-postgres-1`, `casebook-embeddings`, `casebook-vector-db` (not this project's; left alone).
- Networks at baseline: bridge, host, none, kind, `casebook_default`, `roblox-trend-analytics_default`. No kind clusters.
- Host Go caches (`~/go/pkg/mod`, `%LOCALAPPDATA%\go-build`) and npm cache are not used: Go runs with repo-local or Docker-volume caches, npm with `--cache .local/npm-cache`.
- Everything this project creates is labelled `project=go-evm-consensus-lab` or named `evmlab*`.

## Coverage matrix (SPECS §2)

- [ ] Go node and protocol engineering: `node/` -> `tests/go-test.txt`
- [ ] P2P networking: `node/p2p` (libp2p, gossipsub) -> `logs/peers.txt`
- [ ] Consensus protocols: `node/consensus` (Snowball sampling) -> `logs/finality.txt`
- [ ] EVM execution: `node/exec` (go-ethereum `core/vm`) -> `logs/state-roots.txt`
- [ ] Large codebase reading: `docs/geth-notes.md`
- [ ] Open-source quality: `CONTRIBUTING.md`, PR template, CI checks -> `screenshots/05-ci.png`
- [ ] Reliability, crash and catch-up: `scripts/drill-node-crash.sh` -> `logs/crash-drill.txt`
- [ ] Expert Solidity, contract architecture: `contracts/src/` -> `tests/forge-test.txt`
- [ ] Gas and bytecode optimisation: `VaultOptimized.sol`, Yul routine -> `logs/gas-diff.txt`
- [ ] Fixed-point maths, rounding, precision loss: `contracts/src/MulDiv.sol` -> `logs/halmos.txt`
- [ ] Security-first testing, real chain state: fuzz tests, fork test against the private chain -> `tests/forge-fuzz.txt`
- [ ] Formal and static analysis: Halmos, Slither -> `logs/slither.txt`
- [ ] Observability: Prometheus, Grafana -> `screenshots/02-grafana-finality.png`

## Phase 1: Local (SPECS §9)

- [ ] `tests/`: go-test, forge-test, forge-fuzz
- [ ] `logs/`: peers, finality, state-roots, crash-drill, gas-diff, halmos, slither
- [ ] `screenshots/01-grafana-peers.png`, `02-grafana-finality.png`, `03-cast-receipts.png`, `04-gas-diff.png`, `05-ci.png`
- [ ] `scripts/test-all.sh` green, CI green on `main`, proof index complete

## Phase 2: Cloud, Azure (SPECS §10)

- [ ] `screenshots/01-cloud-grafana-finality.png`
- [ ] `logs/cloud-finality.txt`, `logs/cloud-crash-drill.txt`, `resources.txt`

## Phase 3: Destroy (SPECS §11)

- [ ] `destroy.sh` scales apps to 0, empties ACR and the snapshot container, deletes the resource group
- [ ] `verify-destroyed.sh` exits 0 -> `proof/phase3-destroy/verify-destroyed.txt`

## Phase 4: Write-up

- [ ] `docs/PORTFOLIO.md`, `README.md`, `proof/README.md`, `docs/AI_USAGE.md`
