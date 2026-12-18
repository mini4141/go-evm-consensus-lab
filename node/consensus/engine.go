package consensus

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"

	"github.com/mini4141/go-evm-consensus-lab/node/exec"
	"github.com/mini4141/go-evm-consensus-lab/node/mempool"
	"github.com/mini4141/go-evm-consensus-lab/node/metrics"
	"github.com/mini4141/go-evm-consensus-lab/node/p2p"
	"github.com/mini4141/go-evm-consensus-lab/node/store"
)

type Config struct {
	ID              uint64 // this validator, 1..N
	N               uint64 // validator count
	Params          Params
	BlockInterval   time.Duration
	ProposerTimeout time.Duration
}

// Network is the part of the p2p host the engine uses.
type Network interface {
	Peers() []peer.ID
	ValidatorOf(peer.ID) uint64
	GossipPeers() int
	Publish(ctx context.Context, topic string, data []byte) error
	Request(ctx context.Context, p peer.ID, proto protocol.ID, req []byte) ([]byte, error)
}

type Engine struct {
	cfg  Config
	ex   *exec.Executor
	st   *store.Store
	pool *mempool.Pool
	net  Network

	mu      sync.Mutex
	head    *types.Header
	headAt  time.Time
	round   int
	hashes  []common.Hash          // finalised hash by height
	heights map[common.Hash]uint64 // finalised height by hash
	cands   map[common.Hash]*exec.Result
	future  map[uint64]*types.Block // gossiped blocks one or two heights ahead, kept while we catch up
	sb      *Snowball
	syncing atomic.Bool
}

// ValidatorAddress is the coinbase used by validator id when it proposes.
func ValidatorAddress(id uint64) common.Address {
	return common.BytesToAddress(crypto.Keccak256([]byte(fmt.Sprintf("go-evm-consensus-lab/validator/%d", id)))[12:])
}

// ProposerFor is round-robin: height h, round r is proposed by validator ((h+r) mod N)+1.
func ProposerFor(h uint64, round int, n uint64) uint64 { return (h+uint64(round))%n + 1 }

// New loads genesis, replays every stored block to rebuild the in-memory state,
// and returns an engine ready to start.
func New(cfg Config, ex *exec.Executor, st *store.Store, pool *mempool.Pool, alloc []common.Address) (*Engine, error) {
	g, err := ex.Genesis(alloc)
	if err != nil {
		return nil, err
	}
	ex.Register(g.Header())
	e := &Engine{cfg: cfg, ex: ex, st: st, pool: pool, head: g.Header(), headAt: time.Now(),
		hashes: []common.Hash{g.Hash()}, heights: map[common.Hash]uint64{g.Hash(): 0}, cands: map[common.Hash]*exec.Result{},
		future: map[uint64]*types.Block{}}
	top, ok, err := st.Head()
	if err != nil {
		return nil, err
	}
	if !ok {
		return e, st.PutBlock(g, nil)
	}
	if b, err := st.Block(0); err != nil || b == nil || b.Hash() != g.Hash() {
		return nil, fmt.Errorf("stored genesis does not match this config")
	}
	for n := uint64(1); n <= top; n++ {
		b, err := st.Block(n)
		if err != nil || b == nil {
			return nil, fmt.Errorf("replay block %d: %v", n, err)
		}
		res, err := ex.Verify(e.head, b)
		if err != nil {
			return nil, fmt.Errorf("replay block %d: %w", n, err)
		}
		if err := ex.Commit(res); err != nil {
			return nil, err
		}
		e.advance(b)
	}
	slog.Info("replayed local chain", "height", top, "state_root", e.head.Root.Hex())
	return e, nil
}

// SetNetwork attaches the p2p layer (it needs the engine's handlers first).
func (e *Engine) SetNetwork(n Network) { e.net = n }

func (e *Engine) advance(b *types.Block) {
	e.ex.Register(b.Header())
	e.head = b.Header()
	e.hashes = append(e.hashes, b.Hash())
	e.heights[b.Hash()] = b.NumberU64()
	e.headAt, e.round, e.sb = time.Now(), 0, nil
	clear(e.cands)
	metrics.Height.Set(float64(b.NumberU64()))
	// A proposal that arrived while we were behind becomes a candidate as soon as its parent is our head.
	next := b.NumberU64() + 1
	for n := range e.future {
		if n < next {
			delete(e.future, n)
		}
	}
	if fb, ok := e.future[next]; ok {
		delete(e.future, next)
		if fb.ParentHash() == b.Hash() {
			e.tryCandidate(fb)
		}
	}
}

// Run drives proposing and sampling until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		metrics.Peers.Set(float64(len(e.net.Peers())))
		metrics.MempoolSize.Set(float64(e.pool.Size()))
		e.maybePropose(ctx)
		e.poll(ctx)
	}
}

func (e *Engine) maybePropose(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.cands) > 0 || e.syncing.Load() {
		return
	}
	elapsed := time.Since(e.headAt)
	if elapsed > e.cfg.BlockInterval+e.cfg.ProposerTimeout {
		r := int((elapsed - e.cfg.BlockInterval) / e.cfg.ProposerTimeout)
		if r > e.round {
			slog.Info("proposer timeout, next round", "height", e.head.Number.Uint64()+1, "round", r)
			metrics.Rounds.Add(float64(r - e.round))
			e.round = r
		}
	}
	next := e.head.Number.Uint64() + 1
	if elapsed < e.cfg.BlockInterval || ProposerFor(next, e.round, e.cfg.N) != e.cfg.ID {
		return
	}
	st, err := e.ex.State(e.head.Root)
	if err != nil {
		slog.Error("open head state", "err", err)
		return
	}
	txs := e.pool.Pending(st.GetNonce, exec.MaxBlockTxs)
	res, err := e.ex.Build(exec.Proposal{Parent: e.head, Proposer: ValidatorAddress(e.cfg.ID), ProposerID: e.cfg.ID,
		TimeMs: uint64(time.Now().UnixMilli())}, txs)
	if err != nil {
		slog.Error("build block", "err", err)
		return
	}
	e.addCandidate(res)
	enc, _ := rlp.EncodeToBytes(res.Block)
	if err := e.net.Publish(ctx, p2p.TopicBlocks, enc); err != nil {
		slog.Warn("publish block", "err", err)
	}
	slog.Info("proposed", "height", next, "round", e.round, "hash", res.Block.Hash().Hex(), "txs", len(res.Block.Transactions()))
}

// addCandidate must hold mu.
func (e *Engine) addCandidate(res *exec.Result) {
	e.cands[res.Block.Hash()] = res
	if e.sb == nil {
		e.sb = NewSnowball(e.cfg.Params, res.Block.Hash())
	}
}

type queryReq struct {
	Height uint64 `json:"height"`
}
type queryResp struct {
	ID   common.Hash `json:"id"`
	Head uint64      `json:"head"`
}
type syncReq struct {
	From uint64      `json:"from"`
	ID   common.Hash `json:"id"` // when set: fetch this candidate for height From
}
type syncResp struct {
	Blocks [][]byte `json:"blocks"`
}

// HandleQuery answers a peer's Snowball query with our finalised or preferred id.
func (e *Engine) HandleQuery(_ peer.ID, raw []byte) []byte {
	var q queryReq
	_ = json.Unmarshal(raw, &q)
	e.mu.Lock()
	defer e.mu.Unlock()
	r := queryResp{Head: e.head.Number.Uint64()}
	switch {
	case q.Height <= r.Head:
		r.ID = e.hashes[q.Height]
	case q.Height == r.Head+1 && e.sb != nil:
		r.ID = e.sb.Preference()
	}
	out, _ := json.Marshal(r)
	return out
}

// HandleSync serves finalised blocks from a height, or one candidate by id.
func (e *Engine) HandleSync(_ peer.ID, raw []byte) []byte {
	var q syncReq
	_ = json.Unmarshal(raw, &q)
	e.mu.Lock()
	var resp syncResp
	if q.ID != (common.Hash{}) {
		if c, ok := e.cands[q.ID]; ok {
			enc, _ := rlp.EncodeToBytes(c.Block)
			resp.Blocks = append(resp.Blocks, enc)
		}
		e.mu.Unlock()
	} else {
		top := e.head.Number.Uint64()
		e.mu.Unlock()
		for n := q.From; n <= top && len(resp.Blocks) < 256; n++ {
			b, err := e.st.Block(n)
			if err != nil || b == nil {
				break
			}
			enc, _ := rlp.EncodeToBytes(b)
			resp.Blocks = append(resp.Blocks, enc)
		}
	}
	out, _ := json.Marshal(resp)
	return out
}

// HandleBlock processes a gossiped block proposal.
func (e *Engine) HandleBlock(from peer.ID, data []byte) {
	b := new(types.Block)
	if err := rlp.DecodeBytes(data, b); err != nil {
		return
	}
	e.mu.Lock()
	next := e.head.Number.Uint64() + 1
	if b.NumberU64() > next {
		if b.NumberU64() <= next+2 {
			e.future[b.NumberU64()] = b
		}
		e.mu.Unlock()
		go e.syncFrom(context.Background(), from)
		return
	}
	defer e.mu.Unlock()
	e.tryCandidate(b)
}

// tryCandidate must hold mu.
func (e *Engine) tryCandidate(b *types.Block) {
	if b.NumberU64() != e.head.Number.Uint64()+1 || e.cands[b.Hash()] != nil {
		return
	}
	if id := exec.ProposerID(b.Header()); id == 0 || id > e.cfg.N || b.Coinbase() != ValidatorAddress(id) {
		slog.Warn("block from unknown proposer", "height", b.NumberU64())
		return
	}
	res, err := e.ex.Verify(e.head, b)
	if err != nil {
		slog.Warn("reject block", "height", b.NumberU64(), "err", err)
		return
	}
	e.addCandidate(res)
}

// HandleTx adds a gossiped tx to the mempool.
func (e *Engine) HandleTx(_ peer.ID, data []byte) {
	tx := new(types.Transaction)
	if err := tx.UnmarshalBinary(data); err != nil {
		return
	}
	_, _ = e.addTx(tx)
}

func (e *Engine) addTx(tx *types.Transaction) (bool, error) {
	if tx.ChainId().Cmp(e.ex.Config.ChainID) != 0 && tx.Protected() {
		return false, fmt.Errorf("wrong chain id %s", tx.ChainId())
	}
	st, err := e.HeadState()
	if err != nil {
		return false, err
	}
	return e.pool.Add(tx, st.GetNonce)
}

// SendTx validates a raw tx from JSON-RPC, adds it locally and gossips it.
func (e *Engine) SendTx(ctx context.Context, tx *types.Transaction) error {
	added, err := e.addTx(tx)
	if err != nil || !added {
		return err
	}
	enc, _ := tx.MarshalBinary()
	return e.net.Publish(ctx, p2p.TopicTxs, enc)
}

// poll runs one Snowball query over K sampled peers.
func (e *Engine) poll(ctx context.Context) {
	e.mu.Lock()
	if e.sb == nil || e.syncing.Load() {
		e.mu.Unlock()
		return
	}
	height := e.head.Number.Uint64() + 1
	e.mu.Unlock()

	peers := e.net.Peers()
	rand.Shuffle(len(peers), func(i, j int) { peers[i], peers[j] = peers[j], peers[i] })
	if len(peers) > e.cfg.Params.K {
		peers = peers[:e.cfg.Params.K]
	}
	type answer struct {
		p peer.ID
		r queryResp
	}
	answers := make(chan answer, len(peers))
	qctx, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	req, _ := json.Marshal(queryReq{Height: height})
	for _, p := range peers {
		go func(p peer.ID) {
			var r queryResp
			if raw, err := e.net.Request(qctx, p, p2p.ProtoQuery, req); err == nil {
				_ = json.Unmarshal(raw, &r)
			}
			answers <- answer{p, r}
		}(p)
	}
	votes := map[common.Hash]int{}
	var ahead peer.ID
	for range peers {
		a := <-answers
		if a.r.ID != (common.Hash{}) {
			votes[a.r.ID]++
		}
		if a.r.Head > height {
			ahead = a.p
		}
	}
	if ahead != "" {
		go e.syncFrom(ctx, ahead)
		return
	}
	// Fetch any voted block we have not seen (lost gossip or a competing proposal).
	for id, n := range votes {
		e.mu.Lock()
		_, known := e.cands[id]
		e.mu.Unlock()
		if !known && n >= e.cfg.Params.Alpha {
			e.fetchCandidate(ctx, peers, height, id)
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sb == nil || e.head.Number.Uint64()+1 != height {
		return
	}
	if e.sb.RecordPoll(votes) {
		metrics.Queries.WithLabelValues("decided").Inc()
		if res, ok := e.cands[e.sb.Preference()]; ok {
			e.finalize(res, false)
		}
		return
	}
	if len(votes) == 0 {
		metrics.Queries.WithLabelValues("no_quorum").Inc()
	} else {
		metrics.Queries.WithLabelValues("polled").Inc()
	}
}

func (e *Engine) fetchCandidate(ctx context.Context, peers []peer.ID, height uint64, id common.Hash) {
	req, _ := json.Marshal(syncReq{From: height, ID: id})
	for _, p := range peers {
		rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		raw, err := e.net.Request(rctx, p, p2p.ProtoSync, req)
		cancel()
		var resp syncResp
		if err != nil || json.Unmarshal(raw, &resp) != nil || len(resp.Blocks) == 0 {
			continue
		}
		b := new(types.Block)
		if rlp.DecodeBytes(resp.Blocks[0], b) != nil {
			continue
		}
		e.mu.Lock()
		e.tryCandidate(b)
		e.mu.Unlock()
		return
	}
}

// syncFrom pulls finalised blocks from a peer that is ahead and replays them.
func (e *Engine) syncFrom(ctx context.Context, p peer.ID) {
	if !e.syncing.CompareAndSwap(false, true) {
		return
	}
	defer e.syncing.Store(false)
	start := time.Now()
	var total int
	for {
		e.mu.Lock()
		from := e.head.Number.Uint64() + 1
		e.mu.Unlock()
		req, _ := json.Marshal(syncReq{From: from})
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		raw, err := e.net.Request(rctx, p, p2p.ProtoSync, req)
		cancel()
		var resp syncResp
		if err != nil || json.Unmarshal(raw, &resp) != nil || len(resp.Blocks) == 0 {
			break
		}
		for _, enc := range resp.Blocks {
			b := new(types.Block)
			if rlp.DecodeBytes(enc, b) != nil {
				return
			}
			e.mu.Lock()
			if b.NumberU64() != e.head.Number.Uint64()+1 {
				e.mu.Unlock()
				continue
			}
			res, err := e.ex.Verify(e.head, b)
			if err == nil {
				e.finalize(res, true)
				total++
			}
			e.mu.Unlock()
			if err != nil {
				slog.Warn("sync: bad block", "height", b.NumberU64(), "err", err)
				return
			}
		}
	}
	if total > 0 {
		e.mu.Lock()
		h := e.head
		e.mu.Unlock()
		slog.Info("caught up from peer", "peer", e.net.ValidatorOf(p), "blocks", total, "height", h.Number.Uint64(),
			"state_root", h.Root.Hex(), "took_ms", time.Since(start).Milliseconds())
	}
}

// finalize commits a decided block; must hold mu.
func (e *Engine) finalize(res *exec.Result, synced bool) {
	if err := e.ex.Commit(res); err != nil {
		slog.Error("commit", "err", err)
		return
	}
	b := res.Block
	recs := map[common.Hash][]byte{}
	for i, tx := range b.Transactions() {
		recs[tx.Hash()] = e.receiptJSON(b, tx, res.Receipts[i])
	}
	if err := e.st.PutBlock(b, recs); err != nil {
		slog.Error("store block", "err", err)
		return
	}
	e.advance(b)
	st, err := e.ex.State(b.Root())
	if err == nil {
		e.pool.Prune(st.GetNonce)
	}
	fin := time.Now().UnixMilli() - int64(exec.ProposalTimeMs(b.Header()))
	if synced {
		metrics.SyncedBlocks.Inc()
	} else {
		metrics.FinalityMs.Observe(float64(fin))
		metrics.LastFinalityMs.Set(float64(fin))
	}
	metrics.BlockGas.Set(float64(b.GasUsed()))
	metrics.BlockTxs.Add(float64(len(b.Transactions())))
	if len(b.Transactions()) > 0 || b.NumberU64()%30 == 0 {
		slog.Info("finalized", "height", b.NumberU64(), "hash", b.Hash().Hex(), "state_root", b.Root().Hex(),
			"txs", len(b.Transactions()), "gas", b.GasUsed(), "proposer", exec.ProposerID(b.Header()),
			"finality_ms", fin, "synced", synced)
	}
}

func (e *Engine) receiptJSON(b *types.Block, tx *types.Transaction, r *types.Receipt) []byte {
	from, _ := types.Sender(e.ex.Signer(), tx)
	price := exec.EffectivePrice(tx, b.BaseFee())
	r.EffectiveGasPrice = price
	if r.Logs == nil {
		r.Logs = []*types.Log{}
	}
	raw, _ := r.MarshalJSON()
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	m["from"] = from
	m["to"] = tx.To()
	m["type"] = hexutil.Uint64(tx.Type())
	if m["root"] == "0x" {
		delete(m, "root") // post-Byzantium receipts carry status, not root
	}
	if r.ContractAddress == (common.Address{}) {
		m["contractAddress"] = nil
	}
	out, _ := json.Marshal(m)
	return out
}

// --- read side used by JSON-RPC ---

func (e *Engine) ChainID() *big.Int { return e.ex.Config.ChainID }

func (e *Engine) Head() *types.Header {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.head
}

func (e *Engine) HeadState() (*state.StateDB, error) { return e.ex.State(e.Head().Root) }

func (e *Engine) BlockByNumber(n uint64) (*types.Block, error) { return e.st.Block(n) }

func (e *Engine) BlockByHash(h common.Hash) (*types.Block, error) {
	e.mu.Lock()
	n, ok := e.heights[h]
	e.mu.Unlock()
	if !ok {
		return nil, nil
	}
	return e.st.Block(n)
}

func (e *Engine) Receipt(h common.Hash) ([]byte, error)               { return e.st.Receipt(h) }
func (e *Engine) TxLocation(h common.Hash) (*store.TxLocation, error) { return e.st.TxLocation(h) }
func (e *Engine) Executor() *exec.Executor                            { return e.ex }
func (e *Engine) PendingNonce(a common.Address, stateNonce uint64) uint64 {
	return e.pool.NextNonce(a, stateNonce)
}
func (e *Engine) PeerCount() int   { return len(e.net.Peers()) }
func (e *Engine) GossipPeers() int { return e.net.GossipPeers() }
