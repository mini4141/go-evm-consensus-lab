# go-evm-consensus-lab

[![ci](https://github.com/mini4141/go-evm-consensus-lab/actions/workflows/ci.yml/badge.svg)](https://github.com/mini4141/go-evm-consensus-lab/actions/workflows/ci.yml)

A five-node private chain written in Go, and the Solidity contracts that run on it.

- **Nodes** (`node/`): go-libp2p with gossipsub for transactions and blocks, Snowball-style repeated random sampling to agree on each block, the go-ethereum EVM (`core/vm`, `core/state` over an in-memory trie database) to execute it, Pebble for blocks, receipts and state roots, and a JSON-RPC subset that `cast` and `forge` talk to.
- **Contracts** (`contracts/`): a share vault in a naive and a gas-optimised version (packed storage, custom errors, unchecked loops, a Yul `transferFrom`), a fixed-point `mulDiv` with explicit rounding, Foundry unit and fuzz tests, Halmos symbolic tests and Slither.
- **Observability**: Prometheus metrics from every node (finality time, peers, block gas, mempool) and a provisioned Grafana dashboard.
- **Cloud**: the same five nodes on Azure Container Apps (libp2p over internal TCP ingress), ACR, Blob Storage for chain snapshots and Log Analytics, all from Terraform.

The provable behaviour: 200 signed transfers sent with `cast` finalise with the **same block hash and state root on all five nodes**; with node 4 stopped, 100 more still finalise, and node 4 catches up from its peers to the same root. The optimised vault passes the same tests as the naive one and uses less gas in every one of them.

```mermaid
flowchart LR
  W[cast / forge] -->|JSON-RPC| N1[node 1]
  N1 <-->|gossipsub| N2[node 2]
  N1 <--> N3[node 3]
  N2 <--> N4[node 4]
  N3 <--> N5[node 5]
  N4 <--> N5
  subgraph node
    MP[mempool] --> BB[block builder] --> CS[Snowball consensus] --> EX[EVM executor] --> DB[(Pebble)]
  end
  N1 & N2 & N3 & N4 & N5 --> PR[Prometheus] --> GR[Grafana]
```

## Quickstart (local)

Needs Docker and a POSIX shell (Git Bash on Windows). Go, Foundry, Halmos and Slither run in containers.

```bash
git clone --recurse-submodules https://github.com/mini4141/go-evm-consensus-lab && cd go-evm-consensus-lab
scripts/dev-up.sh            # 5 nodes + Prometheus + Grafana, deploys the vaults with forge script
scripts/drill-finality.sh    # 200 transfers with cast, compares hash and state root on every node
scripts/drill-node-crash.sh  # stop node 4, 100 more transfers, restart, catch-up
scripts/test-all.sh          # every test layer (SKIP_CHAIN=1 for the ones without a chain)
scripts/dev-down.sh          # VOLUMES=1 also drops the chain data
```

- JSON-RPC: http://127.0.0.1:18545 (nodes 2-5 on 18546-18549), Grafana: http://127.0.0.1:13000, Prometheus: http://127.0.0.1:19090.
- The funded test key is generated into `.local/keys.env` (gitignored). Chain id 424242 is private; no public network keys or endpoints are used.

## Deploy and destroy (Azure)

```bash
az login                         # once
scripts/deploy.sh                # Terraform stage 1, images to ACR, Terraform stage 2, contracts
scripts/capture-proof.sh phase2  # drills, fork test, snapshot to Blob, resource list, screenshots
scripts/destroy.sh && scripts/verify-destroyed.sh
```

Region `southeastasia`, everything in `rg-go-evm-consensus-lab`, tagged `Project=go-evm-consensus-lab, Ephemeral=true`. Deploy runs from a workstation; CI never holds cloud credentials.

## Layout

```
node/        cmd/node  p2p/  consensus/  mempool/  exec/  rpc/  store/  metrics/
contracts/   src/ (Vault.sol, VaultOptimized.sol, MulDiv.sol)  test/  script/  foundry.toml
deploy/      docker-compose.yml  prometheus/  grafana/  rpc/ (Caddy for the cloud RPC)
infra/       Terraform (azurerm + azapi)
scripts/     dev-up, seed, drills, test-all, capture-proof, deploy, destroy, verify-destroyed
tools/       contract toolchain image (Foundry, Halmos, Slither)
docs/        consensus.md, geth-notes.md, DECISIONS.md, PORTFOLIO.md, AI_USAGE.md
```

## More

- Proof index: [proof/README.md](proof/README.md)
- Write-up: [docs/PORTFOLIO.md](docs/PORTFOLIO.md)
- Consensus parameters: [docs/consensus.md](docs/consensus.md); how geth was wired: [docs/geth-notes.md](docs/geth-notes.md)
- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md)
