package keeper

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestPaymentBroadcastCommittedBindings(t *testing.T) {
	ctx, k, r, _, permit, tx, _ := signedSettlementFixture(t)
	var raw bytes.Buffer
	if e := tx.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	server := NewMsgServerImpl(k)
	if _, e := server.SubmitWithdrawalSignature(ctx, &types.MsgSubmitWithdrawalSignature{Sender: r.Owner, PermitId: permit.ID[:], SignedTx: raw.Bytes()}); e != nil {
		t.Fatal(e)
	}
	v, e := k.PaymentBroadcastView(ctx, broadcast.Query{PermitID: permit.ID})
	if e != nil {
		t.Fatal(e)
	}
	if v.Signed == nil || !bytes.Equal(v.Signed.SignedTx, raw.Bytes()) || v.CanonicalInclusion || v.Phase != redemption.PhaseAwaitingBitcoin {
		t.Fatal("unexpected payment view", v.Phase)
	}
	// Returned data must not alias the stored value.
	v.Signed.SignedTx[0] ^= 1
	again, e := k.PaymentBroadcastView(ctx, broadcast.Query{PermitID: permit.ID})
	if e != nil || !bytes.Equal(again.Signed.SignedTx, raw.Bytes()) {
		t.Fatal("mutable store view", e)
	}
	page, e := k.PaymentCandidates(ctx, [32]byte{}, 8)
	if e != nil || len(page.IDs) != 1 || page.IDs[0] != permit.ID {
		t.Fatal("candidate missing", page.IDs, e)
	}
	if _, e = k.PaymentCandidates(ctx, [32]byte{}, 9); e == nil {
		t.Fatal("accepted oversized page")
	}
	// Nonempty v1 images must not silently drop new index obligations.
	image, e := k.exportRedemption(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var old withdrawalImage
	if e = json.Unmarshal(image, &old); e != nil {
		t.Fatal(e)
	}
	if old.Version != 2 {
		t.Fatalf("snapshot version %d", old.Version)
	}
	old.Version = 1
	encoded, _ := json.Marshal(old)
	if e = k.initRedemption(ctx, encoded); e == nil {
		t.Fatal("legacy snapshot accepted")
	}
}
func TestPaymentCandidatesSeekAndPageLimit(t *testing.T) {
	ctx, k, _, _, permit, _, _ := signedSettlementFixture(t)
	store := ctx.KVStore(k.storeKey)
	// Synthetic public permit rows test iterator bounds, without treating these
	// rows as complete valid chain state or network-ready payment contracts.
	for i := 1; i <= 100; i++ {
		// Malformed rows outside the requested range must never be visited.
		key := redemption.PaymentPendingKey([32]byte{byte(i)})
		store.Set(key, []byte("invalid"))
	}
	// A seek beyond all entries must not touch malformed historical rows.
	page, e := k.PaymentCandidates(ctx, [32]byte{255}, 8)
	if e != nil || len(page.IDs) != 0 {
		t.Fatal("scanned historical prefix", e)
	}
	if _, e = k.PaymentBroadcastView(ctx, broadcast.Query{PermitID: permit.ID, Limit: 1}); e == nil {
		t.Fatal("ambiguous query")
	}
}

func TestPaymentCandidatesExhaustedCacheIterator(t *testing.T) {
	ctx, k, r, _, permit, tx, _ := signedSettlementFixture(t)
	// CreateQueryContext in the live host wraps the version in cache stores.
	// The pinned SDK reports Error on normal cache iterator exhaustion.
	cache, _ := ctx.CacheContext()
	page, e := k.PaymentCandidates(cache, [32]byte{}, 8)
	if e != nil || len(page.IDs) != 0 {
		t.Fatal("empty cache index", e)
	}
	var raw bytes.Buffer
	if e = tx.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	if _, e = NewMsgServerImpl(k).SubmitWithdrawalSignature(cache, &types.MsgSubmitWithdrawalSignature{Sender: r.Owner, PermitId: permit.ID[:], SignedTx: raw.Bytes()}); e != nil {
		t.Fatal(e)
	}
	page, e = k.PaymentCandidates(cache, [32]byte{}, 8)
	if e != nil || len(page.IDs) != 1 || page.IDs[0] != permit.ID {
		t.Fatal("normal cached page exhaustion", e)
	}
}

func TestPaymentBroadcastRejectsForgedMaterial(t *testing.T) {
	ctx, k, r, _, permit, tx, _ := signedSettlementFixture(t)
	var raw bytes.Buffer
	if e := tx.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	if _, e := NewMsgServerImpl(k).SubmitWithdrawalSignature(ctx, &types.MsgSubmitWithdrawalSignature{Sender: r.Owner, PermitId: permit.ID[:], SignedTx: raw.Bytes()}); e != nil {
		t.Fatal(e)
	}
	v, e := k.PaymentBroadcastView(ctx, broadcast.Query{PermitID: permit.ID})
	if e != nil {
		t.Fatal(e)
	}
	v.Height = ctx.BlockHeight()
	if e = broadcast.ValidatePaymentView(v); e != nil {
		t.Fatal("valid committed contract rejected", e)
	}
	for _, field := range []string{"chain", "raw", "txid", "plan"} {
		t.Run(field, func(t *testing.T) {
			copy := v
			signed := *v.Signed
			signed.SignedTx = bytes.Clone(signed.SignedTx)
			copy.Signed = &signed
			switch field {
			case "chain":
				copy.ChainID = "other"
			case "raw":
				copy.Signed.SignedTx[len(copy.Signed.SignedTx)-1] ^= 1
			case "txid":
				copy.Signed.TxID[0] ^= 1
			case "plan":
				copy.Permit.PlanID[0] ^= 1
			}
			if e := broadcast.ValidatePaymentView(copy); e == nil {
				t.Fatal("forged material accepted")
			}
		})
	}
}
