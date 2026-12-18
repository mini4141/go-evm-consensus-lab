// Package mempool holds pending signed transactions per sender, ordered by nonce.
package mempool

import (
	"bytes"
	"errors"
	"sort"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var ErrNonceTooLow = errors.New("nonce too low")

type Pool struct {
	mu     sync.Mutex
	signer types.Signer
	byFrom map[common.Address]map[uint64]*types.Transaction
	size   int
}

func New(signer types.Signer) *Pool {
	return &Pool{signer: signer, byFrom: map[common.Address]map[uint64]*types.Transaction{}}
}

// Add validates the signature and stores the tx. stateNonce is the sender's current nonce.
// It returns false when the tx is already known.
func (p *Pool) Add(tx *types.Transaction, stateNonce func(common.Address) uint64) (bool, error) {
	from, err := types.Sender(p.signer, tx)
	if err != nil {
		return false, err
	}
	if tx.Nonce() < stateNonce(from) {
		return false, ErrNonceTooLow
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.byFrom[from]
	if m == nil {
		m = map[uint64]*types.Transaction{}
		p.byFrom[from] = m
	}
	if old, ok := m[tx.Nonce()]; ok && old.Hash() == tx.Hash() {
		return false, nil
	} else if !ok {
		p.size++
	}
	m[tx.Nonce()] = tx
	return true, nil
}

// Pending returns executable txs: senders in address order, each sender's
// consecutive nonces starting at its state nonce, capped at max.
func (p *Pool) Pending(stateNonce func(common.Address) uint64, max int) []*types.Transaction {
	p.mu.Lock()
	defer p.mu.Unlock()
	senders := make([]common.Address, 0, len(p.byFrom))
	for a := range p.byFrom {
		senders = append(senders, a)
	}
	sort.Slice(senders, func(i, j int) bool { return bytes.Compare(senders[i][:], senders[j][:]) < 0 })
	var out []*types.Transaction
	for _, a := range senders {
		for n := stateNonce(a); ; n++ {
			tx, ok := p.byFrom[a][n]
			if !ok || len(out) == max {
				break
			}
			out = append(out, tx)
		}
	}
	return out
}

// Prune drops every tx whose nonce is below the sender's new state nonce.
func (p *Pool) Prune(stateNonce func(common.Address) uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for a, m := range p.byFrom {
		n := stateNonce(a)
		for nonce := range m {
			if nonce < n {
				delete(m, nonce)
				p.size--
			}
		}
		if len(m) == 0 {
			delete(p.byFrom, a)
		}
	}
}

// NextNonce is the nonce after the sender's highest consecutive pending tx.
func (p *Pool) NextNonce(a common.Address, stateNonce uint64) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := stateNonce
	for {
		if _, ok := p.byFrom[a][n]; !ok {
			return n
		}
		n++
	}
}

func (p *Pool) Size() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.size
}
