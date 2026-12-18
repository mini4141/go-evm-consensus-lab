// Package consensus implements teaching-grade Snowball over block ids
// (repeated random sampling, honest majority only) and the engine that
// proposes, samples, finalises and catches up.
package consensus

import "github.com/ethereum/go-ethereum/common"

// Params are the Snowball sampling parameters (see docs/consensus.md).
type Params struct {
	K     int // peers sampled per query
	Alpha int // votes for one id needed for a successful query
	Beta  int // consecutive successful queries for the same id needed to decide
}

// Snowball is the decision state for one height.
type Snowball struct {
	p          Params
	preference common.Hash
	last       common.Hash
	count      int
	confidence map[common.Hash]int
	decided    bool
}

func NewSnowball(p Params, initial common.Hash) *Snowball {
	return &Snowball{p: p, preference: initial, confidence: map[common.Hash]int{}}
}

func (s *Snowball) Preference() common.Hash { return s.preference }
func (s *Snowball) Decided() bool           { return s.decided }

// RecordPoll applies one query result: votes maps a block id to how many of
// the K sampled peers answered it. It returns true once the preference is decided.
func (s *Snowball) RecordPoll(votes map[common.Hash]int) bool {
	if s.decided {
		return true
	}
	var winner common.Hash
	ok := false
	for id, n := range votes {
		if id != (common.Hash{}) && n >= s.p.Alpha {
			winner, ok = id, true
		}
	}
	if !ok {
		s.count = 0
		return false
	}
	s.confidence[winner]++
	if s.confidence[winner] > s.confidence[s.preference] {
		s.preference = winner
	}
	if winner != s.last {
		s.last, s.count = winner, 1
	} else {
		s.count++
	}
	if s.count >= s.p.Beta && s.last == s.preference {
		s.decided = true
	}
	return s.decided
}
