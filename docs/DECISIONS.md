# Decisions

One line per decision: date, decision, reason.

- 2026-12-18: go-ethereum v1.16.3, go-libp2p v0.41.1, go-libp2p-pubsub v0.14.2, Pebble v1.1.5. Newest releases whose `go.mod` still says Go 1.23 (geth 1.16.4+ needs Go 1.24, libp2p 0.42+ needs 1.23.8+ toolchains with newer deps).
- 2026-12-18: Go tests and the node image build with `golang:1.23-bookworm` (Go 1.23.12); the host has Go 1.27, used only for quick local compiles with `GOTOOLCHAIN=local`. Keeps the spec's Go 1.23 and leaves the host Go caches untouched.
- 2026-12-18: Foundry, Halmos and Slither run in one project image (`tools/Dockerfile`: python:3.12-slim-trixie, Foundry v1.11.0, forge-managed solc 0.8.39, Halmos 0.3.3, Slither 0.11.6) instead of host installs. Same versions as CI; removed with the project's images.
- 2026-12-18: solc 0.8.39 (the newest 0.8.x; 0.9.0 exists but the spec says Solidity 0.8), EVM version Cancun. Prague is switched off in the chain config so the node and solc agree.
- 2026-12-18: OpenZeppelin Contracts v5.7.0 and forge-std v1.18.0 as git submodules (the Foundry convention).
- 2026-12-18: Validator libp2p keys and coinbase addresses are derived from the validator index (sha256 seed). Peers are configured by index only. Teaching shortcut, documented in `docs/consensus.md`.
- 2026-12-18: libp2p uses only the TCP transport (no QUIC): Container Apps carries TCP, not UDP, so local and cloud run the same transport.
- 2026-12-18: Proposer fallback: after `BLOCK_INTERVAL + PROPOSER_TIMEOUT` (4 s) without a candidate the round goes up and the next validator proposes. Needed so finality continues while a validator is down.
- 2026-12-18: Fixed base fee of 1 gwei, block gas limit 30M, at most 500 txs per block. No fee market in the lab; keeps scripts predictable.
- 2026-12-18: JSON-RPC serves more than the six methods in the spec (`eth_getCode`, `eth_getStorageAt`, `eth_getTransactionCount`, `eth_estimateGas`, `eth_gasPrice`, `eth_feeHistory`, `eth_getBlockBy*`, `eth_getTransactionByHash`): `forge script` and fork tests need them.
- 2026-12-18: State is kept in memory (as the spec says) and rebuilt on start by replaying the Pebble blocks through the EVM; Pebble holds blocks, receipts, tx locations and per-height state roots.
- 2026-12-18: Halmos proves rounding direction (charge never below payout, gap at most one unit, no gap on exact division, division by zero reverts) over all inputs. Exact quotient bounds (`down * d <= x * y < (down + 1) * d`) timed out at 180 s with yices, bitwuzla and bitwuzla-abs (256-bit division bit-blasting), so they are covered by the 10,000-run fuzz test.
- 2026-12-18: Slither runs with `--fail-high` on `src/` (excluding `lib/`, `test/`, `script/`). The only finding is informational (inline assembly in `VaultOptimized._pull`, intentional).
- 2026-12-18: `using SafeCast for uint256` on a parenthesised expression made Slither fail to build IR for two functions; switched to `SafeCast.toUint128(...)` calls.
- 2026-12-18: `forge script` writes broadcast and cache files to `/tmp` inside the tools container: renaming the recovery lock on the Windows bind mount failed with "permission denied".
- 2026-12-18: Gas comparison runs the same `VaultTest` suite against both vaults (`VAULT_IMPL=naive|optimized`), so `forge snapshot --diff` matches test names one to one.
- 2026-12-18: Local ports 18545-18549 (nodes), 19090 (Prometheus), 13000 (Grafana), bound to 127.0.0.1, to avoid clashes with other projects on this PC.
- 2026-12-18: Azure: node apps are `azapi_resource` (Microsoft.App/containerApps 2026-01-01) because azurerm 5.16 has no `additionalPortMappings`. Each node has internal HTTP ingress (JSON-RPC and /metrics at http://nodeN) plus an internal TCP mapping 4001 -> 400N for libp2p (TCP exposed ports are unique per environment). Prometheus, Grafana and RPC apps use `azurerm_container_app`.
- 2026-12-18: The Container Apps environment is VNet-integrated (workload profiles, Consumption profile, /23 delegated subnet): TCP ingress needs a custom VNet. No NAT gateway; default outbound only.
- 2026-12-18: The public RPC app is Caddy 2.10: `/` proxies node1 and `/nodeN/` node N, so the cross-node state-root check runs from this PC without public node endpoints of their own.
- 2026-12-18: ACR admin user (password as a Container Apps secret) instead of a managed identity with AcrPull: avoids role-assignment propagation delays inside a short cloud window.
- 2026-12-18: Log Analytics retention 30 days, the minimum for PerGB2018 (1 day is not available); daily cap 1 GB; deleted with the group.
- 2026-12-18: Cloud crash drill deactivates node4's revision through `az rest` (the `containerapp` CLI extension is not installed; core `az` commands only). The new replica starts with empty ephemeral storage, so it catches up entirely from peers.
- 2026-12-18: Chain snapshots are `GET /export` from node1 (concatenated RLP blocks, the `geth export` format), gzipped and uploaded to the Blob container `snapshots`.
- 2026-12-18: Gossipsub direct peers for the static validator set (`pubsub.WithDirectPeers`): blocks are always pushed to every validator, no mesh grafting or prune backoff after a restart.
- 2026-12-18: Fix found by the crash drill: a node one block behind dropped the next gossiped proposal while syncing, so it stayed one behind and only ever synced. Proposals up to two heights ahead are now buffered and become candidates when their parent is finalised (after restart, node4 decides 24 of 24 blocks in 30 s through Snowball, 0 by sync).
- 2026-12-18: `/status` reports `gossipPeers` next to `peers`, and `synced_blocks_total` counts blocks taken from peers over `/sync/1`.
