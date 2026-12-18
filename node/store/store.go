// Package store keeps finalised blocks, receipts and state roots in Pebble.
//
// Keys: b/<height> block RLP, r/<txhash> receipt JSON, t/<txhash> height+index,
// s/<height> state root, h head height.
package store

import (
	"encoding/binary"
	"errors"

	"github.com/cockroachdb/pebble"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

type Store struct{ db *pebble.DB }

func Open(dir string) (*Store, error) {
	db, err := pebble.Open(dir, &pebble.Options{})
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func u64(n uint64) []byte                     { b := make([]byte, 8); binary.BigEndian.PutUint64(b, n); return b }
func key(prefix string, suffix []byte) []byte { return append([]byte(prefix), suffix...) }

// TxLocation is where a finalised transaction sits.
type TxLocation struct {
	Height uint64
	Index  uint64
}

// PutBlock writes a finalised block, its receipts (already JSON-encoded) and the new head atomically.
func (s *Store) PutBlock(b *types.Block, receipts map[common.Hash][]byte) error {
	enc, err := rlp.EncodeToBytes(b)
	if err != nil {
		return err
	}
	batch := s.db.NewBatch()
	n := b.NumberU64()
	_ = batch.Set(key("b/", u64(n)), enc, nil)
	_ = batch.Set(key("s/", u64(n)), b.Root().Bytes(), nil)
	for i, tx := range b.Transactions() {
		_ = batch.Set(key("t/", tx.Hash().Bytes()), append(u64(n), u64(uint64(i))...), nil)
		_ = batch.Set(key("r/", tx.Hash().Bytes()), receipts[tx.Hash()], nil)
	}
	_ = batch.Set([]byte("h"), u64(n), nil)
	return batch.Commit(pebble.Sync)
}

func (s *Store) get(k []byte) ([]byte, bool, error) {
	v, closer, err := s.db.Get(k)
	if errors.Is(err, pebble.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer closer.Close()
	return append([]byte(nil), v...), true, nil
}

// Head returns the stored head height; ok is false on an empty store.
func (s *Store) Head() (uint64, bool, error) {
	v, ok, err := s.get([]byte("h"))
	if !ok || err != nil {
		return 0, ok, err
	}
	return binary.BigEndian.Uint64(v), true, nil
}

func (s *Store) Block(n uint64) (*types.Block, error) {
	v, ok, err := s.get(key("b/", u64(n)))
	if !ok || err != nil {
		return nil, err
	}
	b := new(types.Block)
	return b, rlp.DecodeBytes(v, b)
}

func (s *Store) Receipt(h common.Hash) ([]byte, error) {
	v, _, err := s.get(key("r/", h.Bytes()))
	return v, err
}

func (s *Store) TxLocation(h common.Hash) (*TxLocation, error) {
	v, ok, err := s.get(key("t/", h.Bytes()))
	if !ok || err != nil {
		return nil, err
	}
	return &TxLocation{Height: binary.BigEndian.Uint64(v), Index: binary.BigEndian.Uint64(v[8:])}, nil
}
