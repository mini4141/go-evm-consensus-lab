package exec

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Two executors fed the same block must agree on hash and state root, and the
// verifier must accept what the builder produced.
func TestBuildThenVerifyGivesSameBlockHash(t *testing.T) {
	key, _ := crypto.HexToECDSA("8f2a55949038a9610f50fb23b5883af3b4ecb3c3bb792cbcefbd1542c692be63")
	from := crypto.PubkeyToAddress(key.PublicKey)
	to := common.HexToAddress("0x00000000000000000000000000000000000000aa")

	builder, verifier := New(424242), New(424242)
	g1, _ := builder.Genesis([]common.Address{from})
	g2, _ := verifier.Genesis([]common.Address{from})
	if g1.Hash() != g2.Hash() {
		t.Fatal("genesis differs")
	}
	builder.Register(g1.Header())
	verifier.Register(g2.Header())

	signer := builder.Signer()
	txs := []*types.Transaction{
		types.MustSignNewTx(key, signer, &types.LegacyTx{Nonce: 0, To: &to, Value: big.NewInt(7), Gas: 21000, GasPrice: big.NewInt(2e9)}),
		types.MustSignNewTx(key, signer, &types.DynamicFeeTx{ChainID: big.NewInt(424242), Nonce: 1, To: &to, Value: big.NewInt(5),
			Gas: 21000, GasFeeCap: big.NewInt(2e9), GasTipCap: big.NewInt(1e9)}),
		types.MustSignNewTx(key, signer, &types.LegacyTx{Nonce: 9, To: &to, Gas: 21000, GasPrice: big.NewInt(2e9)}), // nonce gap: dropped
	}
	res, err := builder.Build(Proposal{Parent: g1.Header(), Proposer: common.HexToAddress("0xbb"), ProposerID: 1, TimeMs: 1_700_000_000_000}, txs)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Block.Transactions()); n != 2 {
		t.Fatalf("block has %d txs, want 2", n)
	}
	if res.Block.GasUsed() != 42000 {
		t.Fatalf("gas used = %d, want 42000", res.Block.GasUsed())
	}
	got, err := verifier.Verify(g2.Header(), res.Block)
	if err != nil {
		t.Fatal(err)
	}
	if got.Block.Hash() != res.Block.Hash() || got.Block.Root() != res.Block.Root() {
		t.Fatal("verifier produced a different block")
	}
	if err := verifier.Commit(got); err != nil {
		t.Fatal(err)
	}
	st, _ := verifier.State(got.Block.Root())
	if st.GetBalance(to).Uint64() != 12 || st.GetNonce(from) != 2 {
		t.Fatalf("balance %d nonce %d, want 12 and 2", st.GetBalance(to).Uint64(), st.GetNonce(from))
	}
}
