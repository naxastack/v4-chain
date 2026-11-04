package keeper

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// Unlike returning to the old block, re-mining the same transaction needs a new
// inclusion proof after the fork's initial reconciliation has already finished.
func remintedPositionFixture(t *testing.T) (sdk.Context, Keeper, *types.MsgSubmitTxEvidence, *types.MsgCreditDeposit) {
	t.Helper()
	ctx, k, proofs, credit := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, err := server.SubmitTxEvidence(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := server.CreditDeposit(ctx, credit); err != nil {
		t.Fatal(err)
	}
	var tx wire.MsgTx
	if err := tx.Deserialize(bytes.NewReader(proofs[1].RawTx)); err != nil {
		t.Fatal(err)
	}
	parent := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 120)
	replacement := mineTx(parent, &tx)
	a := mine(replacement, 121)
	b := mine(a, 122)
	forkCtx := ctx.WithBlockHeight(3)
	if _, err := k.SubmitHeaders(forkCtx, [][]byte{raw(parent), raw(replacement), raw(a), raw(b)}); err != nil {
		t.Fatal(err)
	}
	if err := k.ReconcileSources(forkCtx); err != nil {
		t.Fatal(err)
	}
	s, err := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if err != nil || !s.Paused || s.Reconciling || s.ReserveSat != 0 || s.SupplySat != 1000 {
		t.Fatal(s, err)
	}
	return ctx.WithBlockHeight(4), k, proof(&tx, replacement, credit.Sender), credit
}

func TestNewPositionRestoreStartsReconciliation(t *testing.T) {
	ctx, k, p, credit := remintedPositionFixture(t)
	server := NewMsgServerImpl(k)
	if _, err := server.SubmitTxEvidence(ctx, p); err != nil {
		t.Fatal(err)
	}
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	s, err := issuance.Summary(w)
	if err != nil || !s.Paused || !s.Reconciling || s.ReserveSat != 1000 || s.SupplySat != 1000 || s.DeficitSat != 0 {
		t.Fatal("restored source must request reconciliation without directly clearing pause", s, err)
	}
	// A duplicate proof must not restart an in-progress bounded scan.
	cursor := []byte("retained-reconcile-cursor")
	ctx.KVStore(k.storeKey).Set(sourceCursorKey, cursor)
	if _, err := server.SubmitTxEvidence(ctx, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ctx.KVStore(k.storeKey).Get(sourceCursorKey), cursor) {
		t.Fatal("duplicate reset reconciliation cursor")
	}
	ctx.KVStore(k.storeKey).Delete(sourceCursorKey)
	if err := k.ReconcileSources(ctx); err != nil {
		t.Fatal(err)
	}
	s, err = issuance.Summary(w)
	if err != nil || s.Paused || s.Reconciling || s.ReserveSat != 1000 || s.SupplySat != 1000 {
		t.Fatal(s, err)
	}
	r, err := server.CreditDeposit(ctx, credit)
	if err != nil || !r.AlreadyCredited || r.Credit.AmountSat != 1000 {
		t.Fatal(r, err)
	}
	if err := issuance.PauseForUnauthorizedSpend(w); err != nil {
		t.Fatal(err)
	}
	if err := k.startSourceReconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if err := k.ReconcileSources(ctx); err != nil {
		t.Fatal(err)
	}
	s, err = issuance.Summary(w)
	if err != nil || !s.Paused || s.Reason != "known_spent" {
		t.Fatal("reconciliation cleared known-spend pause", s, err)
	}
}

func TestNewPositionRestoreOuterFailureRollsBack(t *testing.T) {
	ctx, k, p, _ := remintedPositionFixture(t)
	tx, _ := ctx.CacheContext()
	server := NewMsgServerImpl(k)
	if _, err := server.SubmitTxEvidence(tx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := server.CreditDeposit(tx, nil); err == nil {
		t.Fatal("expected later message failure")
	}
	w := sdkReader{ctx.KVStore(k.storeKey)}
	s, err := issuance.Summary(w)
	if err != nil || s.Reconciling || !s.Paused || s.ReserveSat != 0 || s.SupplySat != 1000 || ctx.KVStore(k.storeKey).Has(sourceCursorKey) {
		t.Fatal("discarded SDK restore leaked state", s, err)
	}
}

func TestNewPositionRestoreKeepsActiveCursor(t *testing.T) {
	ctx, k, p, _ := remintedPositionFixture(t)
	if err := k.startSourceReconcile(ctx); err != nil {
		t.Fatal(err)
	}
	cursor := []byte("bounded-scan-already-in-progress")
	ctx.KVStore(k.storeKey).Set(sourceCursorKey, cursor)
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, p); err != nil {
		t.Fatal(err)
	}
	s, err := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if err != nil || !s.Reconciling || !s.Paused || s.ReserveSat != 1000 || !bytes.Equal(ctx.KVStore(k.storeKey).Get(sourceCursorKey), cursor) {
		t.Fatal("restoration restarted active reconciliation", s, err)
	}
}

func TestCreditReorgAndCanonicalReturnNeverRemint(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := server.CreditDeposit(ctx, msg); e != nil {
		t.Fatal(e)
	}
	chain, e := k.chain(ctx, true)
	if e != nil {
		t.Fatal(e)
	}
	info, e := chain.Header(chain.Tip().Hash)
	if e != nil {
		t.Fatal(e)
	}
	var original wire.BlockHeader
	if original.Deserialize(bytes.NewReader(info.Raw)) != nil {
		t.Fatal("header decode")
	}
	parent := chaincfg.RegressionNetParams.GenesisBlock.Header
	var fork [][]byte
	for i := 0; i < 4; i++ {
		parent = mine(parent, byte(120+i))
		fork = append(fork, raw(parent))
	}
	reorgCtx := ctx.WithBlockHeight(3)
	if _, e = k.SubmitHeaders(reorgCtx, fork); e != nil {
		t.Fatal(e)
	}
	if e = k.ReconcileSources(reorgCtx); e != nil {
		t.Fatal(e)
	}
	summary, e := issuance.Summary(sdkReader{reorgCtx.KVStore(k.storeKey)})
	if e != nil || !summary.Paused || summary.SupplySat != 1000 || summary.ReserveSat != 0 {
		t.Fatal(summary, e)
	}
	a := mine(original, 126)
	b := mine(a, 127)
	restoreCtx := ctx.WithBlockHeight(4)
	if _, e = k.SubmitHeaders(restoreCtx, [][]byte{raw(a), raw(b)}); e != nil {
		t.Fatal(e)
	}
	if e = k.ReconcileSources(restoreCtx); e != nil {
		t.Fatal(e)
	}
	summary, e = issuance.Summary(sdkReader{restoreCtx.KVStore(k.storeKey)})
	if e != nil || summary.Paused || summary.SupplySat != 1000 || summary.ReserveSat != 1000 {
		t.Fatal(summary, e)
	}
	result, e := server.CreditDeposit(restoreCtx, msg)
	if e != nil || !result.AlreadyCredited {
		t.Fatal(result, e)
	}
}
func TestReconcileBudgetFenceAndResume(t *testing.T) {
	ctx, k, _, msg := creditFixture(t)
	ref, _, _ := msg.CoreRefs()
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	// Synthetic inventory rows test pagination only. They are NOT authenticated
	// funding proofs, are never credited, and are not exported as a valid genesis.
	for i := 0; i < 129; i++ {
		op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: uint32(i)}
		out := classification.OutputFact{Outpoint: op, AmountSat: 1, Positions: []classification.PositionRef{{Evidence: ref, Height: 2}}}
		data, _ := json.Marshal(out)
		if e := w.Put(append([]byte(classification.Prefix+"output/"), classification.OutpointKey(op)...), data); e != nil {
			t.Fatal(e)
		}
		if e := issuance.ObserveSource(w, issuance.Source{Outpoint: op, AmountSat: 1, Active: true, Restricted: true}); e != nil {
			t.Fatal(e)
		}
	}
	if e := k.startSourceReconcile(ctx); e != nil {
		t.Fatal(e)
	}
	if e := k.ReconcileSources(ctx); e != nil {
		t.Fatal(e)
	}
	s, _ := issuance.Summary(w)
	if !s.Reconciling {
		t.Fatal("unbounded one-block reconciliation")
	}
	cursor := bytes.Clone(ctx.KVStore(k.storeKey).Get(sourceCursorKey))
	if len(cursor) == 0 {
		t.Fatal("missing bounded inventory cursor")
	}
	if e := k.ensureSourceReconcile(ctx); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(ctx.KVStore(k.storeKey).Get(sourceCursorKey), cursor) {
		t.Fatal("repeated inventory request reset 128-row progress")
	}
	resumed := NewKeeper(k.storeKey)
	if e := resumed.ReconcileSources(ctx.WithBlockHeight(3)); e != nil {
		t.Fatal(e)
	}
	s, _ = issuance.Summary(w)
	if s.Reconciling || s.ReserveSat != 129 || s.SupplySat != 0 || s.RestrictedSat != 129 {
		t.Fatal(s)
	}
}
