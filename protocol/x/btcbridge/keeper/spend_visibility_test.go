package keeper

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func spendVisibilityFixture(t *testing.T) (sdk.Context, Keeper, *types.MsgCreditDeposit, *types.MsgSubmitTxEvidence) {
	t.Helper()
	ctx, k, proofs, credit := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	var id chainhash.Hash
	copy(id[:], credit.TxRef.Txid)
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: id}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(900, []byte{0x51}))
	chain, e := k.chain(ctx, true)
	if e != nil {
		t.Fatal(e)
	}
	info, e := chain.Header(chain.Tip().Hash)
	if e != nil {
		t.Fatal(e)
	}
	var parent wire.BlockHeader
	if parent.Deserialize(bytes.NewReader(info.Raw)) != nil {
		t.Fatal("decode")
	}
	spend := mineTx(parent, tx)
	tip := mine(spend, 111)
	if _, e = k.SubmitHeaders(ctx.WithBlockHeight(3), [][]byte{raw(spend), raw(tip)}); e != nil {
		t.Fatal(e)
	}
	return ctx.WithBlockHeight(4), k, credit, proof(tx, spend, credit.Sender)
}
func TestSameNaxaBlockSpendVisibilityAndNoVeto(t *testing.T) {
	for _, creditFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "spend_first", true: "credit_first"}[creditFirst], func(t *testing.T) {
			ctx, k, credit, spend := spendVisibilityFixture(t)
			server := NewMsgServerImpl(k)
			// Both orderings remain admissible material. D13's existing actual-position
			// check is separate; no cross-SDK spend-conflict rejection is introduced.
			for _, msgs := range [][]sdk.Msg{{spend, credit}, {credit, spend}} {
				if _, needs, e := k.ResolveAdmissionMaterial(ctx, msgs); e != nil || len(needs) != 3 {
					t.Fatal(needs, e)
				}
			}
			if creditFirst {
				tx, commit := ctx.CacheContext()
				if _, e := server.CreditDeposit(tx, credit); e != nil {
					t.Fatal(e)
				}
				commit()
			}
			tx, commit := ctx.CacheContext()
			if _, e := server.SubmitTxEvidence(tx, spend); e != nil {
				t.Fatal(e)
			}
			commit()
			if !creditFirst {
				tx, _ := ctx.CacheContext()
				if _, e := server.CreditDeposit(tx, credit); !errors.Is(e, types.ErrCreditUnavailable) {
					t.Fatal(e)
				}
			}
			s, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			if e != nil || !s.Paused {
				t.Fatal(s, e)
			}
			want := int64(0)
			if creditFirst {
				want = 1000
			}
			if s.SupplySat != want {
				t.Fatal(s)
			}
		})
	}
}
func TestFailedSpendSDKDoesNotBecomeAcceptedFact(t *testing.T) {
	for _, creditFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "failed_before", true: "failed_after"}[creditFirst], func(t *testing.T) {
			ctx, k, credit, spend := spendVisibilityFixture(t)
			server := NewMsgServerImpl(k)
			if creditFirst {
				if _, e := server.CreditDeposit(ctx, credit); e != nil {
					t.Fatal(e)
				}
			}
			tx, _ := ctx.CacheContext()
			if _, e := server.SubmitTxEvidence(tx, spend); e != nil {
				t.Fatal(e)
			}
			if _, e := server.CreditDeposit(tx, nil); e == nil {
				t.Fatal("injected later SDK failure ignored")
			}
			// Discard this whole SDK transaction, including its valid earlier proof.
			if !creditFirst {
				if _, e := server.CreditDeposit(ctx, credit); e != nil {
					t.Fatal(e)
				}
			}
			s, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			if e != nil || s.Paused || s.SupplySat != 1000 || s.ReserveSat != 1000 {
				t.Fatal(s, e)
			}
		})
	}
}
