package keeper

import (
	"bytes"
	"errors"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestAdmissionAggregateRawBoundary(t *testing.T) {
	ctx, k, template := evidenceFixture(t)
	makeTx := func(size int) (*wire.MsgTx, []byte) {
		tx := wire.NewMsgTx(2)
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, nil))
		tx.TxIn[0].PreviousOutPoint.Index = 1
		// Large scripts use a five-byte varint above 65535, three bytes otherwise.
		overhead := 64
		if size < 65535 {
			overhead = 62
		}
		tx.AddTxOut(wire.NewTxOut(1000, make([]byte, size-overhead)))
		var raw bytes.Buffer
		if err := tx.Serialize(&raw); err != nil {
			t.Fatal(err)
		}
		if raw.Len() != size {
			t.Fatalf("fixture size %d != %d", raw.Len(), size)
		}
		return tx, raw.Bytes()
	}
	big, rawBig := makeTx(100 << 10)
	small, rawSmall := makeTx((1 << 20) - 10*len(rawBig))
	bh, sh := big.TxHash(), small.TxHash()
	current, err := k.chain(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	info, err := current.Header(current.Tip().Hash)
	if err != nil {
		t.Fatal(err)
	}
	var parent wire.BlockHeader
	if err = parent.Deserialize(bytes.NewReader(info.Raw)); err != nil {
		t.Fatal(err)
	}
	a := mine(parent, 3)
	a.MerkleRoot = blockchain.HashMerkleBranches(&bh, &sh)
	a.Nonce = 0
	for {
		id := a.BlockHash()
		if blockchain.HashToBig(&id).Cmp(blockchain.CompactToBig(a.Bits)) <= 0 {
			break
		}
		a.Nonce++
	}
	b := mine(a, 4)
	if _, err = k.SubmitHeaders(ctx, [][]byte{raw(a), raw(b)}); err != nil {
		t.Fatal(err)
	}
	block := a.BlockHash()
	m1 := *template
	m1.BlockHash = block[:]
	m1.RawTx = rawBig
	m1.MerkleSiblings = [][]byte{sh[:]}
	m2 := m1
	m2.TxIndex = 1
	m2.RawTx = rawSmall
	m2.MerkleSiblings = [][]byte{bh[:]}
	msgs := make([]sdk.Msg, 0, 11)
	for i := 0; i < 10; i++ {
		msgs = append(msgs, &m1)
	}
	msgs = append(msgs, &m2)
	if _, needs, e := k.ResolveAdmissionMaterial(ctx, msgs); e != nil || len(needs) != 2 {
		t.Fatal("exact 1 MiB should pass", e)
	}
	over := m2
	over.RawTx = append(bytes.Clone(m2.RawTx), 0)
	msgs[10] = &over
	if _, _, e := k.ResolveAdmissionMaterial(ctx, msgs); !errors.Is(e, types.ErrBudget) {
		t.Fatal("1 MiB+1 must fail before proof parsing", e)
	}
}
