package mempool

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestPendingIsNonceOrderedAndStopsAtGaps(t *testing.T) {
	signer := types.LatestSignerForChainID(big.NewInt(424242))
	key, _ := crypto.GenerateKey()
	from := crypto.PubkeyToAddress(key.PublicKey)
	to := common.HexToAddress("0x1")
	p := New(signer)
	state := func(common.Address) uint64 { return 3 }
	for _, n := range []uint64{5, 3, 4, 7, 2} { // 2 is below the state nonce, 6 is missing
		tx := types.MustSignNewTx(key, signer, &types.LegacyTx{Nonce: n, To: &to, Gas: 21000, GasPrice: big.NewInt(1)})
		_, err := p.Add(tx, state)
		if n == 2 && err != ErrNonceTooLow {
			t.Fatalf("nonce 2: err = %v, want ErrNonceTooLow", err)
		}
	}
	var got []uint64
	for _, tx := range p.Pending(state, 100) {
		got = append(got, tx.Nonce())
	}
	if len(got) != 3 || got[0] != 3 || got[1] != 4 || got[2] != 5 {
		t.Fatalf("pending nonces = %v, want [3 4 5]", got)
	}
	if n := p.NextNonce(from, 3); n != 6 {
		t.Fatalf("NextNonce = %d, want 6", n)
	}
	p.Prune(func(common.Address) uint64 { return 5 })
	if p.Size() != 2 {
		t.Fatalf("size after prune = %d, want 2 (nonces 5 and 7)", p.Size())
	}
}
