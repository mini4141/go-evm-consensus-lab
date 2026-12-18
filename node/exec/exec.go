// Package exec runs blocks of signed transactions in the go-ethereum EVM over an
// in-memory trie database, and builds the block header that commits to the result.
package exec

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/trie"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/holiman/uint256"
)

const (
	BlockGasLimit = 30_000_000
	MaxBlockTxs   = 500
)

// BaseFee is fixed: the lab has no fee market, so fees stay predictable for scripts.
var BaseFee = big.NewInt(params.GWei)

// GenesisBalance funds each address in the genesis alloc with one million test ether.
var GenesisBalance = new(big.Int).Mul(big.NewInt(1_000_000), big.NewInt(params.Ether))

// ChainConfig returns a config with every fork up to Cancun active from block 0.
func ChainConfig(chainID uint64) *params.ChainConfig {
	c := *params.AllDevChainProtocolChanges
	c.ChainID = new(big.Int).SetUint64(chainID)
	c.PragueTime = nil
	c.BlobScheduleConfig = &params.BlobScheduleConfig{Cancun: params.DefaultCancunBlobConfig}
	return &c
}

// Executor owns the state database. Every committed root stays readable, so
// historical eth_call and eth_getBalance work for any finalised height.
type Executor struct {
	Config *params.ChainConfig
	db     *state.CachingDB
	signer types.Signer
	mu     sync.Mutex // serialises Commit into the shared trie database

	parentsMu sync.RWMutex
	parents   map[common.Hash]common.Hash // finalised block hash -> state root
}

func New(chainID uint64) *Executor {
	cfg := ChainConfig(chainID)
	return &Executor{
		Config:  cfg,
		db:      state.NewDatabase(triedb.NewDatabase(rawdb.NewMemoryDatabase(), triedb.HashDefaults), nil),
		signer:  types.LatestSignerForChainID(cfg.ChainID),
		parents: map[common.Hash]common.Hash{},
	}
}

func (e *Executor) Signer() types.Signer { return e.signer }

// State opens a mutable view of the state at root; changes are discarded unless committed.
func (e *Executor) State(root common.Hash) (*state.StateDB, error) { return state.New(root, e.db) }

// Genesis builds block 0 with the alloc funded and returns it with its committed root.
func (e *Executor) Genesis(alloc []common.Address) (*types.Block, error) {
	st, err := e.State(types.EmptyRootHash)
	if err != nil {
		return nil, err
	}
	for _, a := range alloc {
		st.AddBalance(a, uint256.MustFromBig(GenesisBalance), tracing.BalanceChangeUnspecified)
	}
	root, err := e.commit(st, 0)
	if err != nil {
		return nil, err
	}
	h := &types.Header{
		Number: big.NewInt(0), Root: root, GasLimit: BlockGasLimit, BaseFee: BaseFee,
		Difficulty: big.NewInt(0), UncleHash: types.EmptyUncleHash,
		TxHash: types.EmptyTxsHash, ReceiptHash: types.EmptyReceiptsHash,
	}
	return types.NewBlockWithHeader(h), nil
}

// Result is an executed but not yet committed block.
type Result struct {
	Block    *types.Block
	Receipts []*types.Receipt
	state    *state.StateDB
}

// Proposal is what a proposer puts in a new header.
type Proposal struct {
	Parent     *types.Header
	Proposer   common.Address
	ProposerID uint64
	TimeMs     uint64
}

// Build executes candidate txs on top of parent and keeps the ones that apply,
// returning a sealed block. Used by the proposer.
func (e *Executor) Build(p Proposal, txs []*types.Transaction) (*Result, error) {
	return e.run(e.header(p), txs, false)
}

// Verify re-executes a received block and checks its roots match.
func (e *Executor) Verify(parent *types.Header, b *types.Block) (*Result, error) {
	if b.ParentHash() != parent.Hash() || b.NumberU64() != parent.Number.Uint64()+1 {
		return nil, fmt.Errorf("block %d does not extend %d", b.NumberU64(), parent.Number.Uint64())
	}
	h := types.CopyHeader(b.Header())
	h.Root, h.GasUsed = common.Hash{}, 0
	res, err := e.run(h, b.Transactions(), true)
	if err != nil {
		return nil, err
	}
	if res.Block.Hash() != b.Hash() {
		return nil, fmt.Errorf("state root mismatch at %d: got %s want %s", b.NumberU64(), res.Block.Root(), b.Root())
	}
	return res, nil
}

// Commit writes the executed state into the trie database.
func (e *Executor) Commit(r *Result) error {
	root, err := e.commit(r.state, r.Block.NumberU64())
	if err != nil {
		return err
	}
	if root != r.Block.Root() {
		return fmt.Errorf("committed root %s differs from header %s", root, r.Block.Root())
	}
	return nil
}

func (e *Executor) commit(st *state.StateDB, n uint64) (common.Hash, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return st.Commit(n, true, false)
}

func (e *Executor) header(p Proposal) *types.Header {
	extra := make([]byte, 16)
	binary.BigEndian.PutUint64(extra, p.ProposerID)
	binary.BigEndian.PutUint64(extra[8:], p.TimeMs)
	random := p.Parent.Hash()
	return &types.Header{
		ParentHash: p.Parent.Hash(), Number: new(big.Int).Add(p.Parent.Number, common.Big1),
		Coinbase: p.Proposer, Time: p.TimeMs / 1000, GasLimit: BlockGasLimit, BaseFee: BaseFee,
		Difficulty: big.NewInt(0), MixDigest: random, Extra: extra, UncleHash: types.EmptyUncleHash,
	}
}

// ProposalTimeMs reads the proposer's millisecond timestamp back from the header.
func ProposalTimeMs(h *types.Header) uint64 {
	if len(h.Extra) < 16 {
		return h.Time * 1000
	}
	return binary.BigEndian.Uint64(h.Extra[8:])
}

// ProposerID reads the proposer index back from the header.
func ProposerID(h *types.Header) uint64 {
	if len(h.Extra) < 8 {
		return 0
	}
	return binary.BigEndian.Uint64(h.Extra)
}

func (e *Executor) blockContext(h *types.Header) vm.BlockContext {
	random := h.MixDigest
	return vm.BlockContext{
		CanTransfer: core.CanTransfer, Transfer: core.Transfer,
		GetHash:  func(uint64) common.Hash { return common.Hash{} },
		Coinbase: h.Coinbase, GasLimit: h.GasLimit, BlockNumber: new(big.Int).Set(h.Number),
		Time: h.Time, Difficulty: big.NewInt(0), BaseFee: h.BaseFee, BlobBaseFee: big.NewInt(1),
		Random: &random,
	}
}

func (e *Executor) run(h *types.Header, txs []*types.Transaction, strict bool) (*Result, error) {
	parentRoot, err := e.parentRoot(h)
	if err != nil {
		return nil, err
	}
	st, err := e.State(parentRoot)
	if err != nil {
		return nil, err
	}
	evm := vm.NewEVM(e.blockContext(h), st, e.Config, vm.Config{})
	gp := new(core.GasPool).AddGas(h.GasLimit)
	var used uint64
	var kept []*types.Transaction
	var receipts []*types.Receipt
	for _, tx := range txs {
		if len(kept) == MaxBlockTxs {
			break
		}
		st.SetTxContext(tx.Hash(), len(kept))
		snap := st.Snapshot()
		r, err := core.ApplyTransaction(evm, gp, st, h, tx, &used)
		if err != nil {
			if strict {
				return nil, fmt.Errorf("tx %s: %w", tx.Hash(), err)
			}
			st.RevertToSnapshot(snap)
			continue
		}
		kept = append(kept, tx)
		receipts = append(receipts, r)
	}
	h.GasUsed = used
	h.Root = st.IntermediateRoot(true)
	b := types.NewBlock(h, &types.Body{Transactions: kept}, receipts, trie.NewStackTrie(nil))
	// Receipts were made before the header was sealed: point them and their logs at the final hash.
	for _, r := range receipts {
		r.BlockHash = b.Hash()
		for _, l := range r.Logs {
			l.BlockHash = b.Hash()
		}
	}
	return &Result{Block: b, Receipts: receipts, state: st}, nil
}

// Register remembers a finalised header so blocks built on it can find its state.
func (e *Executor) Register(h *types.Header) {
	e.parentsMu.Lock()
	e.parents[h.Hash()] = h.Root
	e.parentsMu.Unlock()
}

var errUnknownParent = errors.New("unknown parent")

func (e *Executor) parentRoot(h *types.Header) (common.Hash, error) {
	e.parentsMu.RLock()
	defer e.parentsMu.RUnlock()
	root, ok := e.parents[h.ParentHash]
	if !ok {
		return common.Hash{}, fmt.Errorf("%w %s", errUnknownParent, h.ParentHash)
	}
	return root, nil
}

// EffectivePrice is what the sender paid per gas: base fee plus the tip it allowed.
func EffectivePrice(tx *types.Transaction, baseFee *big.Int) *big.Int {
	tip, err := tx.EffectiveGasTip(baseFee)
	if err != nil {
		tip = new(big.Int)
	}
	return new(big.Int).Add(baseFee, tip)
}
