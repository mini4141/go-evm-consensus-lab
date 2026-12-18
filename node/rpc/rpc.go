// Package rpc serves the Ethereum JSON-RPC subset that cast and forge need,
// plus /healthz, /status and /metrics on the same listener.
package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mini4141/go-evm-consensus-lab/node/consensus"
	"github.com/mini4141/go-evm-consensus-lab/node/exec"
)

type Server struct {
	e      *consensus.Engine
	nodeID uint64
}

func New(e *consensus.Engine, nodeID uint64) *Server { return &Server{e: e, nodeID: nodeID} }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /status", s.status)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /export", s.export)
	mux.HandleFunc("POST /", s.serveRPC)
	return mux
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	h := s.e.Head()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"node": s.nodeID, "height": h.Number.Uint64(), "hash": h.Hash(), "stateRoot": h.Root, "peers": s.e.PeerCount(), "gossipPeers": s.e.GossipPeers(),
	})
}

// export streams every finalised block as concatenated RLP, the format of `geth export`.
func (s *Server) export(w http.ResponseWriter, _ *http.Request) {
	head := s.e.Head().Number.Uint64()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Chain-Height", fmt.Sprint(head))
	for n := uint64(0); n <= head; n++ {
		b, err := s.e.BlockByNumber(n)
		if err != nil || b == nil {
			return
		}
		if err := rlp.Encode(w, b); err != nil {
			return
		}
	}
}

type request struct {
	JSONRPC string            `json:"jsonrpc"`
	ID      json.RawMessage   `json:"id"`
	Method  string            `json:"method"`
	Params  []json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return e.Message }

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) serveRPC(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		var reqs []request
		_ = json.Unmarshal(raw, &reqs)
		out := make([]response, len(reqs))
		for i, q := range reqs {
			out[i] = s.call(r.Context(), q)
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	var q request
	_ = json.Unmarshal(raw, &q)
	_ = json.NewEncoder(w).Encode(s.call(r.Context(), q))
}

func (s *Server) call(ctx context.Context, q request) response {
	res, err := s.dispatch(ctx, q.Method, q.Params)
	out := response{JSONRPC: "2.0", ID: q.ID, Result: res}
	if err != nil {
		var re *rpcError
		if !errors.As(err, &re) {
			re = &rpcError{Code: -32000, Message: err.Error()}
		}
		out.Result, out.Error = nil, re
		if q.Method == "eth_sendRawTransaction" {
			slog.Warn("rpc error", "method", q.Method, "err", err)
		}
	}
	return out
}

func arg[T any](p []json.RawMessage, i int) (T, error) {
	var v T
	if i >= len(p) {
		return v, &rpcError{Code: -32602, Message: fmt.Sprintf("missing param %d", i)}
	}
	if err := json.Unmarshal(p[i], &v); err != nil {
		return v, &rpcError{Code: -32602, Message: err.Error()}
	}
	return v, nil
}

func (s *Server) dispatch(ctx context.Context, method string, p []json.RawMessage) (any, error) {
	switch method {
	case "eth_chainId":
		return (*hexutil.Big)(s.e.ChainID()), nil
	case "net_version":
		return s.e.ChainID().String(), nil
	case "web3_clientVersion":
		return "go-evm-consensus-lab/v0.1", nil
	case "net_listening":
		return true, nil
	case "eth_syncing":
		return false, nil
	case "eth_accounts":
		return []common.Address{}, nil
	case "eth_blockNumber":
		return hexutil.Uint64(s.e.Head().Number.Uint64()), nil
	case "eth_gasPrice":
		return (*hexutil.Big)(new(big.Int).Mul(exec.BaseFee, big.NewInt(2))), nil
	case "eth_maxPriorityFeePerGas":
		return (*hexutil.Big)(exec.BaseFee), nil
	case "eth_feeHistory":
		return s.feeHistory(p)
	case "eth_getBalance", "eth_getTransactionCount", "eth_getCode", "eth_getStorageAt":
		return s.account(method, p)
	case "eth_call", "eth_estimateGas":
		return s.callOrEstimate(method, p)
	case "eth_sendRawTransaction":
		data, err := arg[hexutil.Bytes](p, 0)
		if err != nil {
			return nil, err
		}
		tx := new(types.Transaction)
		if err := tx.UnmarshalBinary(data); err != nil {
			return nil, err
		}
		if err := s.e.SendTx(ctx, tx); err != nil {
			return nil, err
		}
		return tx.Hash(), nil
	case "eth_getTransactionReceipt":
		h, err := arg[common.Hash](p, 0)
		if err != nil {
			return nil, err
		}
		r, err := s.e.Receipt(h)
		if err != nil || r == nil {
			return nil, err
		}
		return json.RawMessage(r), nil
	case "eth_getTransactionByHash":
		h, err := arg[common.Hash](p, 0)
		if err != nil {
			return nil, err
		}
		return s.txByHash(h)
	case "eth_getBlockByNumber", "eth_getBlockByHash":
		full := false
		if len(p) > 1 {
			full, _ = arg[bool](p, 1)
		}
		b, err := s.blockFromParam(method, p)
		if err != nil || b == nil {
			return nil, err
		}
		return s.blockJSON(b, full), nil
	}
	return nil, &rpcError{Code: -32601, Message: "method not found: " + method}
}

// blockFromParam resolves a tag, number, hash or EIP-1898 object to a finalised block.
func (s *Server) blockFromParam(method string, p []json.RawMessage) (*types.Block, error) {
	if method == "eth_getBlockByHash" {
		h, err := arg[common.Hash](p, 0)
		if err != nil {
			return nil, err
		}
		return s.e.BlockByHash(h)
	}
	if len(p) == 0 {
		return s.e.BlockByNumber(s.e.Head().Number.Uint64())
	}
	return s.blockAt(p[0])
}

func (s *Server) blockAt(raw json.RawMessage) (*types.Block, error) {
	var tag string
	if json.Unmarshal(raw, &tag) != nil {
		var obj struct {
			BlockNumber *hexutil.Uint64 `json:"blockNumber"`
			BlockHash   *common.Hash    `json:"blockHash"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, &rpcError{Code: -32602, Message: "bad block parameter"}
		}
		if obj.BlockHash != nil {
			return s.e.BlockByHash(*obj.BlockHash)
		}
		if obj.BlockNumber != nil {
			return s.e.BlockByNumber(uint64(*obj.BlockNumber))
		}
		tag = "latest"
	}
	switch tag {
	case "", "latest", "pending", "safe", "finalized":
		return s.e.BlockByNumber(s.e.Head().Number.Uint64())
	case "earliest":
		return s.e.BlockByNumber(0)
	}
	if strings.HasPrefix(tag, "0x") && len(tag) == 66 {
		return s.e.BlockByHash(common.HexToHash(tag))
	}
	n, err := hexutil.DecodeUint64(tag)
	if err != nil {
		return nil, &rpcError{Code: -32602, Message: "bad block number"}
	}
	if n > s.e.Head().Number.Uint64() {
		return nil, &rpcError{Code: -32000, Message: "header not found"}
	}
	return s.e.BlockByNumber(n)
}

func (s *Server) stateAt(p []json.RawMessage, i int) (*state.StateDB, *types.Block, error) {
	raw := json.RawMessage(`"latest"`)
	if i < len(p) {
		raw = p[i]
	}
	b, err := s.blockAt(raw)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, &rpcError{Code: -32000, Message: "header not found"}
	}
	st, err := s.e.Executor().State(b.Root())
	return st, b, err
}

func (s *Server) account(method string, p []json.RawMessage) (any, error) {
	a, err := arg[common.Address](p, 0)
	if err != nil {
		return nil, err
	}
	tagIdx := 1
	if method == "eth_getStorageAt" {
		tagIdx = 2
	}
	st, _, err := s.stateAt(p, tagIdx)
	if err != nil {
		return nil, err
	}
	switch method {
	case "eth_getBalance":
		return (*hexutil.Big)(st.GetBalance(a).ToBig()), nil
	case "eth_getTransactionCount":
		n := st.GetNonce(a)
		if tag, _ := arg[string](p, 1); tag == "pending" {
			n = s.e.PendingNonce(a, n)
		}
		return hexutil.Uint64(n), nil
	case "eth_getCode":
		return hexutil.Bytes(st.GetCode(a)), nil
	default:
		slot, err := arg[hexutil.Big](p, 1)
		if err != nil {
			return nil, err
		}
		return st.GetState(a, common.BigToHash((*big.Int)(&slot))), nil
	}
}

type callArgs struct {
	From  *common.Address `json:"from"`
	To    *common.Address `json:"to"`
	Gas   *hexutil.Uint64 `json:"gas"`
	Value *hexutil.Big    `json:"value"`
	Data  *hexutil.Bytes  `json:"data"`
	Input *hexutil.Bytes  `json:"input"`
}

func (s *Server) callOrEstimate(method string, p []json.RawMessage) (any, error) {
	a, err := arg[callArgs](p, 0)
	if err != nil {
		return nil, err
	}
	_, b, err := s.stateAt(p, 1)
	if err != nil {
		return nil, err
	}
	gas := uint64(exec.BlockGasLimit)
	if a.Gas != nil && uint64(*a.Gas) > 0 && method == "eth_call" {
		gas = uint64(*a.Gas)
	}
	run := func(limit uint64) (*core.ExecutionResult, error) {
		st, err := s.e.Executor().State(b.Root())
		if err != nil {
			return nil, err
		}
		return s.apply(st, b.Header(), a, limit)
	}
	if method == "eth_call" {
		res, err := run(gas)
		if err != nil {
			return nil, err
		}
		if res.Err != nil {
			return nil, revertError(res)
		}
		return hexutil.Bytes(res.ReturnData), nil
	}
	// eth_estimateGas: binary search for the lowest limit that succeeds.
	res, err := run(gas)
	if err != nil {
		return nil, err
	}
	if res.Err != nil {
		return nil, revertError(res)
	}
	lo, hi := res.UsedGas-1, gas
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if r, err := run(mid); err == nil && r.Err == nil {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hexutil.Uint64(hi), nil
}

func (s *Server) apply(st *state.StateDB, h *types.Header, a callArgs, gas uint64) (*core.ExecutionResult, error) {
	from := common.Address{}
	if a.From != nil {
		from = *a.From
	}
	data := []byte(nil)
	if a.Input != nil {
		data = *a.Input
	} else if a.Data != nil {
		data = *a.Data
	}
	value := new(big.Int)
	if a.Value != nil {
		value = a.Value.ToInt()
	}
	random := h.MixDigest
	ctx := vm.BlockContext{
		CanTransfer: core.CanTransfer, Transfer: core.Transfer, GetHash: func(uint64) common.Hash { return common.Hash{} },
		Coinbase: h.Coinbase, GasLimit: h.GasLimit, BlockNumber: h.Number, Time: h.Time, Difficulty: big.NewInt(0),
		BaseFee: h.BaseFee, BlobBaseFee: big.NewInt(1), Random: &random,
	}
	evm := vm.NewEVM(ctx, st, s.e.Executor().Config, vm.Config{NoBaseFee: true})
	msg := &core.Message{From: from, To: a.To, Value: value, GasLimit: gas, GasPrice: new(big.Int),
		GasFeeCap: new(big.Int), GasTipCap: new(big.Int), Data: data, SkipNonceChecks: true, SkipFromEOACheck: true}
	return core.ApplyMessage(evm, msg, new(core.GasPool).AddGas(gas))
}

func revertError(res *core.ExecutionResult) error {
	if errors.Is(res.Err, vm.ErrExecutionReverted) {
		return &rpcError{Code: 3, Message: "execution reverted", Data: hexutil.Bytes(res.Revert())}
	}
	return &rpcError{Code: -32000, Message: res.Err.Error()}
}

func (s *Server) feeHistory(p []json.RawMessage) (any, error) {
	count, _ := arg[hexutil.Uint64](p, 0)
	if count == 0 {
		count = 1
	}
	head := s.e.Head().Number.Uint64()
	if uint64(count) > head+1 {
		count = hexutil.Uint64(head + 1)
	}
	percentiles, _ := arg[[]float64](p, 2)
	base := make([]*hexutil.Big, count+1)
	ratio := make([]float64, count)
	reward := make([][]*hexutil.Big, count)
	for i := range base {
		base[i] = (*hexutil.Big)(exec.BaseFee)
	}
	for i := range reward {
		reward[i] = make([]*hexutil.Big, len(percentiles))
		for j := range percentiles {
			reward[i][j] = (*hexutil.Big)(exec.BaseFee)
		}
	}
	return map[string]any{"oldestBlock": hexutil.Uint64(head + 1 - uint64(count)), "baseFeePerGas": base,
		"gasUsedRatio": ratio, "reward": reward}, nil
}

func (s *Server) txJSON(b *types.Block, i int) map[string]any {
	tx := b.Transactions()[i]
	raw, _ := tx.MarshalJSON()
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	from, _ := types.Sender(s.e.Executor().Signer(), tx)
	m["from"], m["blockHash"], m["blockNumber"], m["transactionIndex"] = from, b.Hash(), hexutil.Uint64(b.NumberU64()), hexutil.Uint64(i)
	if tx.Type() == types.DynamicFeeTxType {
		m["gasPrice"] = (*hexutil.Big)(exec.EffectivePrice(tx, b.BaseFee()))
	}
	return m
}

func (s *Server) txByHash(h common.Hash) (any, error) {
	loc, err := s.e.TxLocation(h)
	if err != nil || loc == nil {
		return nil, err
	}
	b, err := s.e.BlockByNumber(loc.Height)
	if err != nil || b == nil {
		return nil, err
	}
	return s.txJSON(b, int(loc.Index)), nil
}

func (s *Server) blockJSON(b *types.Block, full bool) map[string]any {
	raw, _ := b.Header().MarshalJSON()
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	txs := make([]any, len(b.Transactions()))
	for i, tx := range b.Transactions() {
		if full {
			txs[i] = s.txJSON(b, i)
		} else {
			txs[i] = tx.Hash()
		}
	}
	m["hash"], m["transactions"], m["uncles"] = b.Hash(), txs, []common.Hash{}
	m["size"], m["totalDifficulty"] = hexutil.Uint64(b.Size()), "0x0"
	return m
}
