// Command node runs one validator of the lab chain: libp2p gossip, Snowball
// consensus, go-ethereum EVM execution, Pebble storage and JSON-RPC.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/mini4141/go-evm-consensus-lab/node/consensus"
	"github.com/mini4141/go-evm-consensus-lab/node/exec"
	"github.com/mini4141/go-evm-consensus-lab/node/mempool"
	"github.com/mini4141/go-evm-consensus-lab/node/p2p"
	"github.com/mini4141/go-evm-consensus-lab/node/rpc"
	"github.com/mini4141/go-evm-consensus-lab/node/store"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	n, err := strconv.Atoi(env(k, strconv.Itoa(def)))
	if err != nil {
		fail(fmt.Errorf("%s: %w", k, err))
	}
	return n
}

func envDur(k, def string) time.Duration {
	d, err := time.ParseDuration(env(k, def))
	if err != nil {
		fail(fmt.Errorf("%s: %w", k, err))
	}
	return d
}

func fail(err error) {
	slog.Error("fatal", "err", err)
	os.Exit(1)
}

// parsePeers reads "2@node2:4001,3@node3:4001".
func parsePeers(s string) []p2p.StaticPeer {
	var out []p2p.StaticPeer
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, addr, ok1 := strings.Cut(item, "@")
		host, port, ok2 := strings.Cut(addr, ":")
		n, err1 := strconv.ParseUint(id, 10, 64)
		pn, err2 := strconv.Atoi(port)
		if !ok1 || !ok2 || err1 != nil || err2 != nil {
			fail(fmt.Errorf("bad PEERS entry %q", item))
		}
		out = append(out, p2p.StaticPeer{ID: n, Host: host, Port: pn})
	}
	return out
}

// healthcheck lets the distroless image probe itself (no shell or curl inside).
func healthcheck() {
	addr := env("RPC_ADDR", ":8545")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		healthcheck()
	}
	id := uint64(envInt("NODE_ID", 1))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("node", id))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var alloc []common.Address
	for _, a := range strings.Split(env("GENESIS_ALLOC", ""), ",") {
		if a = strings.TrimSpace(a); common.IsHexAddress(a) {
			alloc = append(alloc, common.HexToAddress(a))
		}
	}
	chainID := uint64(envInt("CHAIN_ID", 424242))
	ex := exec.New(chainID)
	st, err := store.Open(env("DATA_DIR", "./data"))
	if err != nil {
		fail(err)
	}
	defer st.Close()

	cfg := consensus.Config{
		ID: id, N: uint64(envInt("NODE_COUNT", 5)),
		Params:        consensus.Params{K: envInt("SNOWBALL_K", 3), Alpha: envInt("SNOWBALL_ALPHA", 2), Beta: envInt("SNOWBALL_BETA", 5)},
		BlockInterval: envDur("BLOCK_INTERVAL", "1s"), ProposerTimeout: envDur("PROPOSER_TIMEOUT", "3s"),
	}
	eng, err := consensus.New(cfg, ex, st, mempool.New(ex.Signer()), alloc)
	if err != nil {
		fail(err)
	}

	host, err := p2p.New(ctx, p2p.Config{ID: id, Port: envInt("P2P_PORT", 4001), Peers: parsePeers(env("PEERS", "")),
		MDNS: env("MDNS", "false") == "true"})
	if err != nil {
		fail(err)
	}
	defer host.Close()
	host.Handle(p2p.ProtoQuery, eng.HandleQuery)
	host.Handle(p2p.ProtoSync, eng.HandleSync)
	eng.SetNetwork(host)
	if err := host.Subscribe(ctx, p2p.TopicBlocks, eng.HandleBlock); err != nil {
		fail(err)
	}
	if err := host.Subscribe(ctx, p2p.TopicTxs, eng.HandleTx); err != nil {
		fail(err)
	}

	srv := &http.Server{Addr: env("RPC_ADDR", ":8545"), Handler: rpc.New(eng, id).Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fail(err)
		}
	}()
	slog.Info("node started", "chain_id", chainID, "validators", cfg.N, "k", cfg.Params.K, "alpha", cfg.Params.Alpha,
		"beta", cfg.Params.Beta, "rpc", srv.Addr, "height", eng.Head().Number.Uint64())
	eng.Run(ctx)
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	slog.Info("node stopped")
}
