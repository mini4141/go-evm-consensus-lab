// Package metrics exposes the node's Prometheus metrics.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	FinalityMs = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "finality_ms",
		Help:    "Time from block proposal to local finalisation, in milliseconds.",
		Buckets: []float64{100, 250, 500, 750, 1000, 1500, 2000, 3000, 5000, 10000},
	})
	LastFinalityMs = promauto.NewGauge(prometheus.GaugeOpts{Name: "finality_last_ms", Help: "Finality time of the last block."})
	Peers          = promauto.NewGauge(prometheus.GaugeOpts{Name: "peers", Help: "Connected validator peers."})
	BlockGas       = promauto.NewGauge(prometheus.GaugeOpts{Name: "block_gas", Help: "Gas used by the last finalised block."})
	BlockTxs       = promauto.NewCounter(prometheus.CounterOpts{Name: "block_txs_total", Help: "Transactions in finalised blocks."})
	MempoolSize    = promauto.NewGauge(prometheus.GaugeOpts{Name: "mempool_size", Help: "Pending transactions."})
	Height         = promauto.NewGauge(prometheus.GaugeOpts{Name: "height", Help: "Finalised head height."})
	Queries        = promauto.NewCounterVec(prometheus.CounterOpts{Name: "snowball_queries_total", Help: "Snowball queries by outcome."}, []string{"outcome"})
	SyncedBlocks   = promauto.NewCounter(prometheus.CounterOpts{Name: "synced_blocks_total", Help: "Blocks fetched from peers over /sync/1."})
	Rounds         = promauto.NewCounter(prometheus.CounterOpts{Name: "proposer_timeouts_total", Help: "Proposer rounds skipped after a timeout."})
)
