package consensus

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestSnowballDecidesAfterBetaConsecutivePolls(t *testing.T) {
	a, b := common.HexToHash("0xa"), common.HexToHash("0xb")
	sb := NewSnowball(Params{K: 3, Alpha: 2, Beta: 5}, a)

	// A majority for b flips the preference once b's confidence passes a's.
	sb.RecordPoll(map[common.Hash]int{b: 2, a: 1})
	if sb.Preference() != b {
		t.Fatalf("preference = %s, want b", sb.Preference())
	}
	// A poll without alpha votes resets the consecutive counter.
	sb.RecordPoll(map[common.Hash]int{a: 1, b: 1})
	for i := 1; i < 5; i++ {
		if sb.RecordPoll(map[common.Hash]int{b: 3}) {
			t.Fatalf("decided after %d consecutive polls, want 5", i)
		}
	}
	if !sb.RecordPoll(map[common.Hash]int{b: 2}) || !sb.Decided() || sb.Preference() != b {
		t.Fatal("not decided on b after 5 consecutive successful polls")
	}
}

func TestProposerRoundRobin(t *testing.T) {
	got := []uint64{ProposerFor(1, 0, 5), ProposerFor(2, 0, 5), ProposerFor(5, 0, 5), ProposerFor(5, 1, 5)}
	want := []uint64{2, 3, 1, 2}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("ProposerFor case %d = %d, want %d", i, got[i], want[i])
		}
	}
}
