# SPECS.md: Go EVM Consensus Lab

## 1. Summary

A small private chain built to show node, protocol and contract engineering in one place. Five Go **nodes** gossip transactions and blocks over libp2p, agree on each block with Snowball-style repeated random sampling, execute transactions in the go-ethereum EVM and serve a JSON-RPC subset that Foundry and `cast` can talk to. A **contracts** workspace holds a token vault in a naive and a gas-optimised version, a fixed-point `mulDiv` library with explicit rounding, Foundry fuzz tests, Halmos symbolic tests and a Slither report. Prometheus and Grafana show finality time, peers and block gas.

**Demo story:**
1. Start five nodes; Grafana shows five peers each.
2. Deploy both vault versions to the chain with `forge script`.
3. Send 200 signed transfers with `cast`; every node reports the same height and state root.
4. Stop node 4, send 100 more, finality continues; restart node 4, it catches up.
5. Show `forge snapshot --diff` (gas saved), the Halmos proof and the Slither report.
6. Repeat 1 to 4 on Azure Container Apps.

## 2. Requirement coverage matrix

Each row is a requirement found in the mapped jobs, in generic words (no company names). `Covered by` points to code or config. `Proof` points to a file in `proof/`.

| Requirement | Covered by | Proof |
|---|---|---|
| Go node and protocol engineering | `node/` | `tests/go-test.txt` |
| P2P networking | `node/p2p` (libp2p, gossipsub) | `logs/peers.txt` |
| Consensus protocols | `node/consensus` (Snowball sampling) | `logs/finality.txt` |
| EVM execution | `node/exec` (go-ethereum `core/vm`) | `logs/state-roots.txt` |
| Large codebase reading, code as source of truth | `docs/geth-notes.md` (how the EVM pieces were wired) | `docs/geth-notes.md` |
| Open-source quality: reviews, contributor experience | `CONTRIBUTING.md`, PR template, CI checks | `screenshots/05-ci.png` |
| Reliability: crash and catch-up | `scripts/drill-node-crash.sh` | `logs/crash-drill.txt` |
| Expert Solidity, contract architecture | `contracts/src/` | `tests/forge-test.txt` |
| Gas and bytecode optimisation | `VaultOptimized.sol`, Yul routine | `logs/gas-diff.txt` |
| Fixed-point maths, rounding, precision loss | `contracts/src/MulDiv.sol` | `logs/halmos.txt` |
| Security-first testing, real chain state | fuzz tests, fork-style test against the private chain | `tests/forge-fuzz.txt` |
| Formal and static analysis | Halmos, Slither | `logs/slither.txt` |
| Observability | Prometheus, Grafana | `screenshots/02-grafana-finality.png` |

Mapped jobs (internal, kept out of the repo): 12, 13. Headline items: Go, P2P, consensus, EVM, Solidity, gas optimisation.

## 3. Architecture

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

## 4. Repository layout

```
node/        cmd/node  p2p/  consensus/  mempool/  exec/  rpc/  store/  metrics/
contracts/   src/ (Vault.sol, VaultOptimized.sol, MulDiv.sol)  test/  script/  foundry.toml
deploy/      docker-compose.yml  prometheus/  grafana/
infra/  scripts/  docs/  proof/
```

## 5. Features (end-to-end)

### F1: P2P layer
- libp2p host per node, gossipsub topics `txs` and `blocks`, static peers from config plus mDNS locally; peer count metric.
- **Accept:** every node reports four peers.

### F2: Consensus
- Round-robin proposer builds a block every second; nodes run Snowball queries (k=3, alpha=2, beta=5) on the block id and finalise.
- **Accept:** 200 transfers finalise with identical state roots on all nodes.

### F3: EVM execution and JSON-RPC
- Signed legacy and EIP-1559 transactions run in `core/vm` on an in-memory state database committed to Pebble per block; JSON-RPC subset from the stack table.
- **Accept:** `forge script` deploys both vaults and `cast call` reads balances.

### F4: Crash and catch-up
- A stopped node rejoins, requests missing blocks from peers and replays them.
- **Accept:** node 4 reaches the same height and root after restart.

### F5: Contracts and gas
- Vault (deposit, withdraw, share accounting) naive and optimised; `mulDiv` with `Rounding.Down` and `Rounding.Up`.
- **Accept:** both vaults pass the same tests; the optimised one is cheaper in the snapshot diff.

### F6: Verification
- Foundry fuzz tests (10,000 runs), Halmos test that rounding never favours the caller, Slither with no high findings.
- **Accept:** all three reports are saved.

## 6. Data model

- Pebble keys: `b/<height>` block, `r/<txhash>` receipt, `s/<height>` state snapshot root, `h` head
- Block: `{height, parent, proposer, txs[], stateRoot, gasUsed, ts}`

## 7. Interfaces

- **JSON-RPC:** `eth_chainId`, `eth_blockNumber`, `eth_getBalance`, `eth_sendRawTransaction`, `eth_call`, `eth_getTransactionReceipt`
- **Metrics:** `/metrics` (finality_ms, peers, block_gas, mempool_size)
- **libp2p topics:** `txs`, `blocks`; request-response protocol `/sync/1`

## 8. Test plan

| Layer | Test |
|---|---|
| Unit | Go: consensus counter, mempool ordering, block hash |
| Integration | five-node Compose test: finality and crash drill |
| Contracts | `forge test`, fuzz runs, gas snapshot |
| Symbolic | Halmos on `MulDiv` |
| Static | Slither |

## 9. Phase 1: Local

Docker Compose runs five nodes, Prometheus and Grafana; Foundry runs on the host against node 1.

- [ ] `tests/`: go-test, forge-test, forge-fuzz
- [ ] `logs/`: peers, finality, state-roots, crash-drill, gas-diff, halmos, slither
- [ ] `screenshots/01-grafana-peers.png`, `02-grafana-finality.png`, `03-cast-receipts.png`, `04-gas-diff.png`, `05-ci.png`

## 10. Phase 2: Cloud (Azure)

| Local | Azure |
|---|---|
| Compose containers | Container Apps (one app per node) |
| local volumes | Container Apps ephemeral storage plus Blob snapshots |
| local registry | ACR |
| Grafana container | Grafana container app |

`scripts/deploy.sh`:
1. `terraform apply` creates the group, Container Apps environment, ACR, storage account and Log Analytics.
2. Build and push the node image; create five node apps with internal TCP ingress and one public RPC app.
3. Deploy the contracts with `forge script` to the public RPC.
4. Run the transfer load and the crash drill (scale node 4 to 0 and back).

- [ ] `screenshots/01-cloud-grafana-finality.png`
- [ ] `logs/cloud-finality.txt`, `logs/cloud-crash-drill.txt`, `resources.txt`

## 11. Phase 3: Destroy

`destroy.sh` scales apps to 0, empties ACR and the snapshot container, then deletes the resource group. `verify-destroyed.sh` checks for no resource group, Container Apps environment, ACR or storage account.

## 12. Out of scope

No validator staking or slashing, no public network, no wallet UI, no bridges.
