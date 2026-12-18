# Reading go-ethereum: how the EVM pieces are wired

The node embeds go-ethereum v1.16.3 as a library (no `eth` service, no devp2p). These notes record what was read in the geth source to wire it, because the code is the documentation.

## State

- `core/state.New(root, db)` opens a `StateDB` over a `state.Database`. In v1.16 that is a `*state.CachingDB` built with `state.NewDatabase(triedb.NewDatabase(rawdb.NewMemoryDatabase(), triedb.HashDefaults), nil)`: an in-memory key-value store under a hash-scheme trie database and no snapshot tree.
- `StateDB.IntermediateRoot(true)` gives the root after the block's txs (EIP-158 deletes empty accounts); `StateDB.Commit(n, true, false)` writes the dirty trie nodes into the trie database. With the hash scheme every committed root stays readable, which is what lets `eth_call` and `eth_getBalance` take any finalised block number (`node/exec/exec.go`).
- A `StateDB` is single-use per block: candidates each get their own, and only the decided one is committed.

## Executing a transaction

- `core.ApplyTransaction(evm, gasPool, statedb, header, tx, &usedGas)` (in `core/state_processor.go`) converts the tx to a `core.Message` with `types.MakeSigner(config, number, time)`, runs `core.ApplyMessage`, finalises the state for Byzantium+ and builds the receipt (logs, bloom, contract address).
- The receipt takes `header.Hash()` at execution time. The real hash is only known after the state root is set, so `exec.run` rewrites `BlockHash` on receipts and logs after sealing. Reading `MakeReceipt` is how this showed up.
- `vm.NewEVM(blockCtx, statedb, chainConfig, vm.Config{})`: the `BlockContext` needs `CanTransfer`/`Transfer` from `core`, a `GetHash` function, `BaseFee`, `BlobBaseFee` (non-nil once Cancun is active) and `Random` (non-nil marks the chain as post-merge, which enables `PREVRANDAO` and PUSH0-era rules).
- `eth_call` and `eth_estimateGas` use `vm.Config{NoBaseFee: true}` and a `core.Message` with `SkipNonceChecks` and `SkipFromEOACheck`, which is what geth's own `internal/ethapi` does for calls. Gas estimation is a binary search over `ApplyMessage`, like geth's `eth/gasestimator`.

## Chain config

- `params.AllDevChainProtocolChanges` turns on every fork at genesis including Prague. The lab copies it, sets the private chain id and turns Prague off (`PragueTime = nil`) so the Cancun blob schedule is the only one needed. Solidity 0.8.39 targets Cancun (`evm_version = "cancun"` in `foundry.toml`).
- Fees: fixed base fee of 1 gwei. `TransactionToMessage` computes the effective gas price from the header base fee; the proposer's coinbase gets the tip and the base fee is burned, exactly as in `core/state_transition.go`.

## Blocks and JSON-RPC

- `types.NewBlock(header, &types.Body{Transactions: txs}, receipts, trie.NewStackTrie(nil))` derives `TxHash`, `ReceiptHash` and `Bloom`. The block hash commits to the state root, so "same hash" on two nodes means "same state".
- Blocks travel and are stored as RLP (`rlp.EncodeToBytes(block)`), the same encoding geth uses on the wire.
- `types.Header.MarshalJSON` already emits every field Foundry's alloy client expects (`hash`, `baseFeePerGas`, `mixHash`, ...). Receipts needed two fixes to satisfy alloy: `logs` must be `[]` not `null`, and `type` must be present for legacy txs (geth's `gen_receipt_json.go` omits a zero `type`).
- `forge script` and fork tests read state through `eth_getStorageAt`, `eth_getCode`, `eth_getTransactionCount` and `eth_getBlockByNumber` with EIP-1898 block objects, so those are served beyond the six methods in the spec.
