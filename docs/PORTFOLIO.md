# Go EVM Consensus Lab

A five-node blockchain written in Go, and gas-optimised Solidity contracts that run on it, proven locally and on Azure Container Apps.

## The problem

A chain is only as good as how its nodes agree and how cheaply its contracts run. This lab builds both halves end to end: validators that gossip, agree on blocks by repeated random sampling and execute them in a real EVM, and contracts whose gas cost and rounding behaviour are measured and proven rather than assumed.

The one behaviour everything points at: **200 signed transfers sent with `cast` finalise with the same block hash and state root on all five nodes; with one node down, 100 more still finalise; the node comes back and catches up from its peers to the same root.** On the contract side, the optimised vault passes the same tests as the naive one and is cheaper in every one of them.

## Architecture

```mermaid
flowchart LR
  W[cast / forge] -->|JSON-RPC| N1[node 1]
  N1 <-->|gossipsub: txs, blocks| N2[node 2]
  N1 <--> N3[node 3]
  N2 <--> N4[node 4]
  N3 <--> N5[node 5]
  N4 <--> N5
  N1 -. "/snowball/1 queries, /sync/1 catch-up" .- N4
  subgraph node [each node]
    MP[mempool] --> BB[block builder] --> CS[Snowball consensus] --> EX[go-ethereum EVM] --> DB[(Pebble)]
  end
  N1 & N2 & N3 & N4 & N5 -->|/metrics| PR[Prometheus] --> GR[Grafana]
```

On Azure each node is a Container App with two ingresses: internal HTTP (JSON-RPC and metrics at `http://nodeN`) and an internal TCP port mapping for libp2p (4001 exposed as 400N inside the VNet-integrated environment). A Caddy app is the one public RPC; Grafana is public, Prometheus internal. Images come from ACR, chain snapshots go to Blob Storage, console logs to Log Analytics, and everything is Terraform.

```mermaid
flowchart LR
  PC[workstation: cast, forge, scripts] -->|HTTPS| RPC[rpc app: Caddy]
  PC -->|HTTPS| G[grafana app]
  subgraph CAE [Container Apps environment, VNet-integrated, southeastasia]
    RPC -->|http://nodeN| N[node1..node5 apps]
    N <-->|libp2p over internal TCP 4001-4005| N
    P[prometheus app] -->|http://nodeN/metrics| N
    G --> P
  end
  ACR[(ACR Basic)] -.images.-> CAE
  N -.console logs.-> LA[(Log Analytics)]
  PC -->|chain export| B[(Blob: snapshots)]
```

## How consensus works (short)

Height `h` is proposed round-robin; every node re-executes the block and keeps it only if its state root matches. Each node then asks 3 random peers which block they prefer; 2 matching answers make a successful query, and 5 successful queries in a row for the same block finalise it. If the proposer is down, the next validator proposes after 4 seconds. Details and parameters: [consensus.md](consensus.md).

## Stack to requirement

| Requirement (generic) | Technology in this repo | Proof |
|---|---|---|
| Go node and protocol engineering | Go 1.23 node: `node/cmd/node`, `consensus`, `mempool`, `exec`, `rpc`, `store` | [go-test.txt](../proof/phase1-local/tests/go-test.txt) |
| P2P networking | go-libp2p, gossipsub (direct peers), static peers plus mDNS, request-response protocols | [peers.txt](../proof/phase1-local/logs/peers.txt), [cloud-peers.txt](../proof/phase2-cloud/logs/cloud-peers.txt) |
| Consensus protocols | Snowball sampling (k=3, alpha=2, beta=5), round-robin proposer with round fallback | [finality.txt](../proof/phase1-local/logs/finality.txt) |
| EVM execution | go-ethereum `core/vm`, `core/state` on an in-memory trie database | [state-roots.txt](../proof/phase1-local/logs/state-roots.txt) |
| Reading a large codebase | how geth's state, processor and receipts were wired | [geth-notes.md](geth-notes.md) |
| Reliability: crash and catch-up | Pebble replay on restart, `/sync/1` from peers | [crash-drill.txt](../proof/phase1-local/logs/crash-drill.txt), [cloud-crash-drill.txt](../proof/phase2-cloud/logs/cloud-crash-drill.txt) |
| Expert Solidity, contract architecture | `Vault`, `VaultOptimized`, `IVault`, OpenZeppelin ERC20/SafeERC20/SafeCast | [forge-test.txt](../proof/phase1-local/tests/forge-test.txt) |
| Gas and bytecode optimisation | packed `uint128` totals, custom errors, unchecked loops, Yul `transferFrom` | [gas-diff.txt](../proof/phase1-local/logs/gas-diff.txt) |
| Fixed-point maths and rounding | `MulDiv` with `Rounding.Down` / `Rounding.Up` | [halmos.txt](../proof/phase1-local/logs/halmos.txt) |
| Security-first testing on real chain state | 10,000-run fuzzing, fork test against the running chain | [forge-fuzz.txt](../proof/phase1-local/tests/forge-fuzz.txt), [forge-fork.txt](../proof/phase1-local/tests/forge-fork.txt) |
| Formal and static analysis | Halmos symbolic tests, Slither | [halmos.txt](../proof/phase1-local/logs/halmos.txt), [slither.txt](../proof/phase1-local/logs/slither.txt) |
| Observability | Prometheus metrics per node, provisioned Grafana dashboard | [02-grafana-finality.png](../proof/phase1-local/screenshots/02-grafana-finality.png) |
| Open-source quality | CONTRIBUTING, PR template, CI (build, vet, gofmt, tests, fuzz, gas diff, Halmos, Slither, shellcheck, terraform validate) | [05-ci.png](../proof/phase1-local/screenshots/05-ci.png) |
| Cloud and IaC | Azure Container Apps, ACR, Blob Storage, Log Analytics, Terraform (azurerm + azapi) | [resources.txt](../proof/phase2-cloud/resources.txt) |

## Results

| | Local (Docker Compose) | Azure Container Apps |
|---|---|---|
| 200 transfers with `cast` | 200/200 receipts, same hash and root on 5 nodes | 200/200, same hash and root on 5 nodes |
| Mean finality per node | 237-248 ms | 236-246 ms |
| Node 4 down, 100 transfers | finalised on nodes 1, 2, 3, 5; node 4's turns taken over in round 1 | same; 37 of node 4's turns taken over |
| Node 4 back | replays its own Pebble blocks, then syncs the rest from peers | new replica with empty storage syncs 662 blocks from peers in 2.9 s |
| Gas, optimised vs naive | deposit -14.7%, withdraw -12.3%, all 6 shared tests cheaper | |

![Grafana: peers, heights and finality on five local nodes](../proof/phase1-local/screenshots/01-grafana-peers.png)

![200 cast transfers: receipts and identical state roots](../proof/phase1-local/screenshots/03-cast-receipts.png)

![forge snapshot --diff between the two vaults](../proof/phase1-local/screenshots/04-gas-diff.png)

![The same chain on Azure Container Apps](../proof/phase2-cloud/screenshots/01-cloud-grafana-finality.png)

![Cloud crash drill: node 4 off, finality continues, node 4 catches up](../proof/phase2-cloud/screenshots/03-cloud-crash-drill.png)

## What was hard

- **A node one block behind stayed behind.** The crash drill passed, but after restart node 4 kept syncing one block at a time instead of voting. The cause: a proposal for the next height arrived while it was still syncing and was dropped, so it was always one behind. Buffering proposals up to two heights ahead fixed it (24 of 24 blocks then decided by Snowball, 0 by sync). Static validators also became gossipsub direct peers, so a restart never waits on mesh grafting.
- **Making Foundry accept a hand-written JSON-RPC.** `forge script` and fork tests use the alloy client, which is strict: receipts needed `logs: []` instead of `null` and an explicit `type` for legacy transactions (geth's JSON omits a zero type), and forking needs `eth_getStorageAt`, `eth_getCode` and EIP-1898 block parameters.
- **Receipt hashes before the block hash exists.** geth builds each receipt with the header hash at execution time, but the real hash is only known once the state root is in the header; receipts and logs are re-pointed after sealing.
- **Halmos and 256-bit division.** Proving exact quotient bounds timed out with every solver Halmos offers (yices, bitwuzla, bitwuzla-abs), because EVM division is bit-blasted at 256 bits. The symbolic proofs cover rounding direction over all inputs; exact bounds are covered by 10,000-run fuzzing. The trade-off is written down in [DECISIONS.md](DECISIONS.md).
- **libp2p on Container Apps.** TCP ingress needs a VNet-integrated environment, and azurerm has no additional port mappings, so the node apps are `azapi` resources with an internal HTTP ingress plus a TCP mapping per node (exposed ports are unique per environment).

## Cloud cost

One cloud window of 65 minutes (16:28 to 17:33 UTC, most of it waiting for the VNet-integrated environment to delete) in `southeastasia`: five node apps (0.5 vCPU, 1 GiB) and three small apps (0.25 vCPU, 0.5 GiB) on the Consumption plan, ACR Basic, one Standard LRS storage account, Log Analytics with a 1 GB daily cap, and a VNet (free, no NAT gateway). Estimated at **under USD 1** in total. Everything was destroyed and verified afterwards ([verify-destroyed.txt](../proof/phase3-destroy/verify-destroyed.txt)).

## Reproduce

```bash
git clone --recurse-submodules https://github.com/mini4141/go-evm-consensus-lab && cd go-evm-consensus-lab
scripts/dev-up.sh && scripts/test-all.sh          # local: 5 nodes, every test layer and both drills
az login && scripts/deploy.sh                     # Azure
scripts/capture-proof.sh phase2
scripts/destroy.sh && scripts/verify-destroyed.sh
```

Only Docker and a POSIX shell are needed on the host; Go, Foundry, Halmos and Slither run in containers.
