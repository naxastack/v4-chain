package keeper

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func repowEvidence(h wire.BlockHeader) wire.BlockHeader {
	h.Nonce = 0
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}
func TestEvidenceKAndConfiguredCapacity(t *testing.T) {
	seed, source, msg := evidenceFixture(t)
	var a wire.BlockHeader
	var hash [32]byte
	copy(hash[:], msg.BlockHash)
	info, e := source.Header(seed, hash)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.Deserialize(bytes.NewReader(info.Raw)); e != nil {
		t.Fatal(e)
	}
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Params.Evidence.Enabled = true
	g.Params.Evidence.MaxRecords = 1
	ctx, k := fixture(t)
	if e = k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(a)}); e != nil {
		t.Fatal(e)
	}
	if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx.WithBlockHeight(2), msg); !errors.Is(e, types.ErrEvidenceNotConfirmed) {
		t.Fatal("K=1 accepted", e)
	}
	tx := new(wire.MsgTx)
	if e = tx.Deserialize(bytes.NewReader(msg.RawTx)); e != nil {
		t.Fatal(e)
	}
	tx.TxOut[0].Value++
	var second bytes.Buffer
	if e = tx.Serialize(&second); e != nil {
		t.Fatal(e)
	}
	b := mine(a, 20)
	b.MerkleRoot = tx.TxHash()
	b = repowEvidence(b)
	c := mine(b, 21)
	if _, e = k.SubmitHeaders(ctx.WithBlockHeight(3), [][]byte{raw(b), raw(c)}); e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(4)
	first, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	other := *msg
	block := b.BlockHash()
	other.BlockHash = block[:]
	other.RawTx = second.Bytes()
	if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx, &other); !errors.Is(e, types.ErrBudget) {
		t.Fatal("configured capacity ignored", e)
	}
	found, e := NewQueryServer(k).TxEvidence(ctx, evidenceQuery(msg, first.Evidence.Ref.Txid))
	if e != nil || !found.Evidence.Confirmed {
		t.Fatal(e)
	}
	unknown := *msg
	unknown.BlockHash = bytes.Repeat([]byte{99}, 32)
	if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx, &unknown); !errors.Is(e, types.ErrEvidenceNotConfirmed) {
		t.Fatal(e)
	}
}
