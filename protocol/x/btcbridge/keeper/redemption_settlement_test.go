package keeper

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	tssbitcoin "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

type settlementEscrow struct {
	escrowStub
	failBurn bool
}

// No Bitcoin proof is available for a withheld, low-fee or response-unknown
// payment. Advancing host time must not turn that absence into a refund.
// Miner policy itself is outside this deterministic SDK fixture.
func TestWithdrawalSettlementAwaitingPaymentKeepsLiability(t *testing.T) {
	ctx, k, r, p, permit, tx, _ := signedSettlementFixture(t)
	var body bytes.Buffer
	if err := tx.Serialize(&body); err != nil {
		t.Fatal(err)
	}
	server := NewMsgServerImpl(k)
	if _, err := server.SubmitWithdrawalSignature(ctx, &types.MsgSubmitWithdrawalSignature{Sender: r.Owner, PermitId: permit.ID[:], SignedTx: body.Bytes()}); err != nil {
		t.Fatal(err)
	}
	before, err := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if err != nil {
		t.Fatal(err)
	}
	later := ctx.WithBlockHeight(int64(p.Expiry + 10000))
	phase, err := k.WithdrawalSettlementPhase(later, permit.ID)
	if err != nil || phase != redemption.PhaseAwaitingBitcoin {
		t.Fatal("missing proof was treated as payment", phase, err)
	}
	if _, err = server.CancelWithdrawal(later, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); err == nil {
		t.Fatal("delayed signed payment refunded")
	}
	if _, err = server.StartWithdrawalSignAttempt(later, &types.MsgStartWithdrawalSignAttempt{Sender: r.Owner, PermitId: permit.ID[:], Signers: []uint32{1, 2}}); err == nil {
		t.Fatal("delayed signed payment authorized another signature")
	}
	reader := sdkReader{later.KVStore(k.storeKey)}
	after, err := issuance.Summary(reader)
	escrow, bankErr := k.redemptionBank.WithdrawalEscrowSat(later)
	if err != nil || bankErr != nil || before != after || escrow != r.GrossSat {
		t.Fatal("delay changed liability", before, after, escrow, err, bankErr)
	}
	for _, input := range p.Inputs {
		reservation, ok, err := redemption.GetReservation(reader, input.Outpoint)
		if err != nil || !ok || reservation.RequestID != r.ID {
			t.Fatal("delay released input", reservation, ok, err)
		}
	}
	if _, ok, err := redemption.GetSettlement(reader, permit.ID); err != nil || ok {
		t.Fatal("delay settled without proof", ok, err)
	}
}

func TestWithdrawalSettlementChangeMaturityAndNextPlan(t *testing.T) {
	ctx, k, r, p, permit, tx, parent := signedSettlementFixture(t)
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	var op classification.Outpoint
	for i, out := range tx.TxOut {
		if bytes.Equal(out.PkScript, p.Inputs[0].Script) {
			op = classification.Outpoint{Genesis: r.Genesis, TxID: tx.TxHash(), Vout: uint32(i)}
		}
	}
	if _, err := k.ResolveSpendableUTXO(ctx, op); err == nil {
		t.Fatal("immature change selectable")
	}
	tip := mine(block, 83)
	ctx = ctx.WithBlockHeight(6)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(7)
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
		t.Fatal(err)
	}
	w := sdkReader{ctx.KVStore(k.storeKey)}
	if _, ok, err := issuance.GetCredit(w, op); err != nil || ok {
		t.Fatal("change has credit", ok, err)
	}
	source, ok, err := issuance.GetSource(w, op)
	if err != nil || !ok || source.Credited || source.Reason != "change" {
		t.Fatal(source, err)
	}
	before, _ := issuance.Summary(w)
	u, err := k.ResolveSpendableUTXO(ctx, op)
	if err != nil {
		t.Fatal("mature change unresolved", err)
	}
	next := r
	next.ClientID[0]++
	next.CreatedHeight = uint64(ctx.BlockHeight())
	next.State = redemption.Locked
	next.ID = redemption.RequestID(next)
	writer := sdkWriter{w}
	if _, _, err = redemption.CreateLocked(writer, next, func() error { return k.redemptionBank.LockWithdrawal(ctx, next.Owner, next.GrossSat) }); err != nil {
		t.Fatal(err)
	}
	plan, err := redemption.BuildUnsignedPlan(next, []redemption.UTXO{u}, 1, uint64(ctx.BlockHeight()))
	if err != nil {
		t.Fatal(err)
	}
	if err = redemption.ReservePlan(writer, next.ID, plan); err != nil {
		t.Fatal(err)
	}
	after, _ := issuance.Summary(w)
	if after != before {
		t.Fatal("reusing change issued assets", before, after)
	}
}

func TestWithdrawalSettlementHeaderRemovalAndReinclusion(t *testing.T) {
	for _, settled := range []bool{false, true} {
		t.Run(map[bool]string{false: "inclusion_only", true: "settled"}[settled], func(t *testing.T) {
			ctx, k, r, p, permit, tx, parent := signedSettlementFixture(t)
			block := mineTx(parent, tx)
			ctx = ctx.WithBlockHeight(4)
			heads := [][]byte{raw(block)}
			if settled {
				heads = append(heads, raw(mine(block, 84)))
			}
			if _, err := k.SubmitHeaders(ctx, heads); err != nil {
				t.Fatal(err)
			}
			ctx = ctx.WithBlockHeight(5)
			if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
				t.Fatal(err)
			}
			before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			fork1 := mine(parent, 85)
			fork2 := mine(fork1, 86)
			fork3 := mine(fork2, 87)
			ctx = ctx.WithBlockHeight(6)
			if _, err := k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3)}); err != nil {
				t.Fatal(err)
			}
			phase, err := k.WithdrawalSettlementPhase(ctx, permit.ID)
			if err != nil {
				t.Fatal(err)
			}
			moved, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			if settled {
				record, ok, err := redemption.GetSettlement(sdkReader{ctx.KVStore(k.storeKey)}, permit.ID)
				if err != nil || !ok || !record.Displaced || moved.SupplySat != before.SupplySat || moved.ReserveSat != before.ReserveSat-int64(p.ChangeSat) || moved.Reason != "settlement_displaced" {
					t.Fatal("head callback did not displace", record, before, moved, err)
				}
				if err = k.ReconcileSources(ctx); err != nil {
					t.Fatal(err)
				}
				coordinated, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
				if coordinated.ReserveSat != moved.ReserveSat || coordinated.SupplySat != moved.SupplySat {
					t.Fatal("background reconciliation restored settled inputs", moved, coordinated)
				}
				headers, err := k.evidenceHeaders(ctx)
				if err != nil {
					t.Fatal(err)
				}
				candidate, found, err := evidence.LoadCandidate(sdkReader{ctx.KVStore(k.storeKey)}, headers, types.EvidenceConfig(), p.Inputs[0].Ref)
				if err != nil || !found {
					t.Fatal("original deposit evidence", err)
				}
				if err = k.observeControlledSources(ctx, candidate); err != nil {
					t.Fatal(err)
				}
				observed, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
				if observed.ReserveSat != moved.ReserveSat {
					t.Fatal("repeat original deposit observation restored settled input", observed)
				}
			} else if phase == redemption.PhaseIncluded || moved.ReserveSat != before.ReserveSat || moved.SupplySat != before.SupplySat || moved.UnissuedSat != before.UnissuedSat {
				t.Fatal("orphan inclusion exposed or ledger moved", phase, moved, before)
			}
			again := mineTx(fork3, tx)
			tip := mine(again, 88)
			ctx = ctx.WithBlockHeight(7)
			if _, err = k.SubmitHeaders(ctx, [][]byte{raw(again), raw(tip)}); err != nil {
				t.Fatal(err)
			}
			ctx = ctx.WithBlockHeight(8)
			for i := 0; i < 2; i++ {
				if _, err = NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, again)); err != nil {
					t.Fatal(err)
				}
			}
			after, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			want := before
			if !settled {
				want.ReserveSat -= int64(r.GrossSat)
				want.SupplySat -= int64(r.GrossSat)
			}
			if after.ReserveSat != want.ReserveSat || after.SupplySat != want.SupplySat || after.UnissuedSat != want.UnissuedSat || after.Paused {
				t.Fatal("reinclusion double burn or bad restore", before, after)
			}
		})
	}
}

func (b settlementEscrow) BurnLockedWithdrawal(ctx sdk.Context, n uint64) error {
	if allowed, ok := types.SettlementBurnAmount(ctx); !ok || allowed != n {
		return errors.New("missing exact settlement burn capability")
	}
	if err := b.escrowStub.BurnLockedWithdrawal(ctx, n); err != nil {
		return err
	}
	supply, err := b.k.bank.SupplySat(ctx)
	if err != nil {
		return err
	}
	if supply < int64(n) {
		return redemption.ErrState
	}
	encoded, _ := json.Marshal(supply - int64(n))
	ctx.KVStore(b.k.storeKey).Set(testSupplyKey, encoded)
	if b.failBurn {
		return errors.New("injected SDK burn failure after write")
	}
	return nil
}

func TestWithdrawalSettlementSnapshotRestoresBurnAndChange(t *testing.T) {
	for _, prestore := range []bool{false, true} {
		t.Run(map[bool]string{false: "settlement_proof_only", true: "preexisting_evidence"}[prestore], func(t *testing.T) {
			ctx, k, r, _, permit, tx, parent := signedSettlementFixture(t)
			block := mineTx(parent, tx)
			ctx = ctx.WithBlockHeight(4)
			if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(mine(block, 103))}); err != nil {
				t.Fatal(err)
			}
			ctx = ctx.WithBlockHeight(5)
			if prestore {
				if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
				t.Fatal(err)
			}
			params, err := k.ModuleParams(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = k.validateIssuanceSnapshot(ctx, params); err != nil {
				t.Fatal("settled issuance snapshot rejected", err)
			}
			image, err := k.ExportModuleGenesis(ctx)
			if err != nil {
				t.Fatal("export", err)
			}
			fresh, k2 := fixture(t)
			fresh = fresh.WithChainID(ctx.ChainID())
			k2 = k2.WithTSSAuthority(k.tssAuthority).WithIssuance(assetStub{}, bankStub{k: k2, initialSupply: 7000})
			k2 = k2.WithRedemption(settlementEscrow{escrowStub: escrowStub{k: k2}})
			// Test-only bank fixture stands in for separately imported bank genesis.
			// The scalar-1 fixture deliberately has no ceremony/certificate
			// history and cannot stand in for TSS genesis admission. Restore
			// the real header/evidence/issuance/redemption subsystem images;
			// do not disable or weaken the separate TSS snapshot verifier.
			if err = k2.InitGenesis(fresh, Genesis{Params: Params{RuleVersion: image.Params.RuleVersion, Headers: image.Params.HeaderConfig()}, Snapshot: image.HeaderSnapshot}); err != nil {
				t.Fatal(err)
			}
			paramsJSON, _ := json.Marshal(image.Params)
			fresh.KVStore(k2.storeKey).Set(moduleParamsKey, paramsJSON)
			if err = k2.initEvidence(fresh, image.Evidence, image.Params); err != nil {
				t.Fatal("evidence restore", err)
			}
			if err = k2.initIssuance(fresh, *image); err != nil {
				t.Fatal("issuance restore", err)
			}
			if err = k2.initRedemption(fresh, image.WithdrawalSnapshot); err != nil {
				t.Fatal("redemption restore", err)
			}
			if err = k2.validateIssuanceSnapshot(fresh, image.Params); err != nil {
				t.Fatal("restored audit", err)
			}
			sum, err := issuance.Summary(sdkReader{fresh.KVStore(k2.storeKey)})
			if err != nil || sum.ReserveSat != 7000 || sum.SupplySat != 7000 || sum.UnissuedSat != 0 {
				t.Fatal("restored ledger", sum, err)
			}
		})
	}
}

// Synthetic scalar-1 root fixture only, not a network DKG acceptance test.
func signedSettlementFixture(t *testing.T) (sdk.Context, Keeper, redemption.Request, redemption.Plan, redemption.SignPermit, *wire.MsgTx, wire.BlockHeader) {
	return signedSettlementAmountFixture(t, 0)
}

func signedSettlementAmountFixture(t *testing.T, gross uint64) (sdk.Context, Keeper, redemption.Request, redemption.Plan, redemption.SignPermit, *wire.MsgTx, wire.BlockHeader) {
	t.Helper()
	ctx, k, r, p := plannedSigningSDKFixture(t)
	if gross > 0 {
		if _, err := NewMsgServerImpl(k).CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); err != nil {
			t.Fatal(err)
		}
		r.ClientID[0]++
		r.GrossSat = gross
		r.MinReceiveSat = gross - r.MaxFeeSat
		r.ID = redemption.RequestID(r)
		writer := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
		if _, _, err := redemption.CreateLocked(writer, r, func() error { return k.redemptionBank.LockWithdrawal(ctx, r.Owner, r.GrossSat) }); err != nil {
			t.Fatal(err)
		}
		next, err := redemption.BuildUnsignedPlan(r, p.Inputs, 1, uint64(ctx.BlockHeight()))
		if err != nil {
			t.Fatal(err)
		}
		p = next
		if err = redemption.ReservePlan(writer, r.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	k = k.WithRedemption(settlementEscrow{escrowStub: escrowStub{k: k}})
	out, err := NewMsgServerImpl(k).AuthorizeWithdrawal(ctx, &types.MsgAuthorizeWithdrawal{Sender: r.Owner, RequestId: r.ID[:], PlanId: p.ID[:]})
	if err != nil {
		t.Fatal(err)
	}
	var permit redemption.SignPermit
	if err = json.Unmarshal(out.PermitJson, &permit); err != nil {
		t.Fatal(err)
	}
	root, err := k.LoadActiveAddressRoot(ctx, p.Inputs[0].WalletID[:], p.Inputs[0].RootID[:])
	if err != nil {
		t.Fatal(err)
	}
	var pub tssbitcoin.PublicRoot
	copy(pub.Point[:], root.Point)
	copy(pub.ChainCode[:], root.ChainCode[:])
	derived, err := tssbitcoin.DerivePath(pub, p.Inputs[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	var secret btcec.ModNScalar
	secret.SetInt(1)
	for _, step := range derived.Steps {
		var offset btcec.ModNScalar
		offset.SetByteSlice(step.Offset[:])
		secret.Add(&offset)
	}
	key := btcec.PrivKeyFromScalar(&secret)
	script, err := txscript.PayToTaprootScript(txscript.ComputeTaprootKeyNoScript(key.PubKey()))
	if err != nil || !bytes.Equal(script, p.Inputs[0].Script) {
		t.Fatal("unit key derivation", err)
	}
	var tx wire.MsgTx
	if err = tx.Deserialize(bytes.NewReader(p.UnsignedTx)); err != nil {
		t.Fatal(err)
	}
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	for _, u := range p.Inputs {
		fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	}
	hashes := txscript.NewTxSigHashes(&tx, fetch)
	for i := range tx.TxIn {
		digest, err := txscript.CalcTaprootSignatureHash(hashes, txscript.SigHashDefault, &tx, i, fetch)
		if err != nil {
			t.Fatal(err)
		}
		sig, err := schnorr.Sign(txscript.TweakTaprootPrivKey(*key, nil), digest)
		if err != nil {
			t.Fatal(err)
		}
		tx.TxIn[i].Witness = wire.TxWitness{sig.Serialize()}
	}
	chain, err := k.chain(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	head, err := chain.Header(chain.Tip().Hash)
	if err != nil {
		t.Fatal(err)
	}
	var parent wire.BlockHeader
	if err = parent.Deserialize(bytes.NewReader(head.Raw)); err != nil {
		t.Fatal(err)
	}
	return ctx, k, r, p, permit, &tx, parent
}

func TestWithdrawalSettlementZeroChangeReorgPausesUntilReconfirmed(t *testing.T) {
	ctx, k, r, p, permit, tx, parent := signedSettlementAmountFixture(t, 10000)
	if p.ChangeSat != 0 {
		t.Fatal("zero change fixture", p.ChangeSat)
	}
	block := mineTx(parent, tx)
	tip := mine(block, 98)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
		t.Fatal(err)
	}
	fork1 := mine(parent, 99)
	fork2 := mine(fork1, 100)
	fork3 := mine(fork2, 101)
	ctx = ctx.WithBlockHeight(6)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3)}); err != nil {
		t.Fatal(err)
	}
	if err := k.ReconcileSources(ctx); err != nil {
		t.Fatal(err)
	}
	moved, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if !moved.Paused || moved.Reason != "settlement_displaced" || moved.ReserveSat != 0 || moved.SupplySat != 0 {
		t.Fatal("zero-change displaced payment bypassed pause", moved)
	}
	again := mineTx(fork3, tx)
	ctx = ctx.WithBlockHeight(7)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(again), raw(mine(again, 102))}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(8)
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, again)); err != nil {
		t.Fatal(err)
	}
	restored, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if restored.Paused || restored.ReserveSat != 0 || restored.SupplySat != 0 {
		t.Fatal("zero-change reconfirmation", restored)
	}
}

func settlementMessage(t *testing.T, sender string, permit [32]byte, tx *wire.MsgTx, block wire.BlockHeader) *types.MsgSettleWithdrawalPayment {
	t.Helper()
	var body bytes.Buffer
	if err := tx.Serialize(&body); err != nil {
		t.Fatal(err)
	}
	hash := block.BlockHash()
	return &types.MsgSettleWithdrawalPayment{Sender: sender, PermitId: permit[:], RawTx: body.Bytes(), BlockHash: hash[:]}
}

func TestWithdrawalSettlementSDKAtomicDepthAndDisabledPolicy(t *testing.T) {
	ctx, k, r, p, permit, tx, parent := signedSettlementFixture(t)
	ctx = ctx.WithBlockHeight(4)
	block := mineTx(parent, tx)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	msg := settlementMessage(t, r.Owner, permit.ID, tx, block)
	before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	res, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, msg)
	if err != nil || !res.IncludedOnly {
		t.Fatal("shallow inclusion", res, err)
	}
	after, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if before != after {
		t.Fatal("shallow proof moved ledger", before, after)
	}
	tip := mine(block, 81)
	if _, err = k.SubmitHeaders(ctx, [][]byte{raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(6)
	params, _ := k.ModuleParams(ctx)
	params.Withdrawal.Enabled = false
	data, _ := json.Marshal(params)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, data)
	if k.CheckRedemptionFence(ctx) == nil {
		t.Fatal("new work not fenced")
	}
	failed := k.WithRedemption(settlementEscrow{escrowStub: escrowStub{k: k}, failBurn: true})
	if _, err = NewMsgServerImpl(failed).SettleWithdrawalPayment(ctx, msg); err == nil {
		t.Fatal("burn failure ignored")
	}
	after, _ = issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if after != before {
		t.Fatal("SDK cache leaked", before, after)
	}
	for i := 0; i < 2; i++ {
		res, err = NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, msg)
		if err != nil || res.IncludedOnly {
			t.Fatal(res, err)
		}
	}
	after, _ = issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if after.ReserveSat != before.ReserveSat-int64(r.GrossSat) || after.SupplySat != before.SupplySat-int64(r.GrossSat) || after.UnissuedSat != before.UnissuedSat {
		t.Fatal("net settlement", before, after)
	}
	n, _ := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if n != 0 {
		t.Fatal("escrow not burned exactly once", n)
	}
	writer := sdkReader{ctx.KVStore(k.storeKey)}
	for _, u := range p.Inputs {
		if _, ok, _ := redemption.GetReservation(writer, u.Outpoint); ok {
			t.Fatal("reservation retained")
		}
	}
	found := false
	for _, event := range ctx.EventManager().Events() {
		if event.Type == "btc_withdrawal_settlement" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing settlement event")
	}
}

func TestWithdrawalSettlementScannerRecognizesOnlyPlannedTx(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(map[bool]string{false: "planned", true: "other_txid"}[conflict], func(t *testing.T) {
			ctx, k, r, p, _, tx, parent := signedSettlementFixture(t)
			if conflict {
				tx.TxOut[0].Value--
			}
			block := mineTx(parent, tx)
			tip := mine(block, 82)
			ctx = ctx.WithBlockHeight(4)
			if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(tip)}); err != nil {
				t.Fatal(err)
			}
			ctx = ctx.WithBlockHeight(5)
			before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner)); err != nil {
				t.Fatal(err)
			}
			after, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
			source, _, _ := issuance.GetSource(sdkReader{ctx.KVStore(k.storeKey)}, p.Inputs[0].Outpoint)
			if conflict {
				if !after.Paused || source.Reason != "known_spent" {
					t.Fatal("unknown spend not isolated", source, after)
				}
			} else if after != before || source.Reason == "known_spent" {
				t.Fatal("planned scan changed ledger", source, before, after)
			}
		})
	}
}

func TestWithdrawalSettlementUnknownChangeSpendNeverRefunds(t *testing.T) {
	ctx, k, r, p, permit, tx, parent := signedSettlementFixture(t)
	block := mineTx(parent, tx)
	tip := mine(block, 89)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
		t.Fatal(err)
	}
	var change classification.Outpoint
	for i, out := range tx.TxOut {
		if bytes.Equal(out.PkScript, p.Inputs[0].Script) {
			change = classification.Outpoint{Genesis: r.Genesis, TxID: tx.TxHash(), Vout: uint32(i)}
		}
	}
	unknown := wire.NewMsgTx(2)
	unknown.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: change.TxID, Index: change.Vout}, nil, nil))
	unknown.AddTxOut(wire.NewTxOut(int64(p.ChangeSat)-100, []byte{0x51}))
	spentBlock := mineTx(tip, unknown)
	spentTip := mine(spentBlock, 90)
	ctx = ctx.WithBlockHeight(6)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(spentBlock), raw(spentTip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(7)
	before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	for i := 0; i < 2; i++ {
		if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(unknown, spentBlock, r.Owner)); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	source, _, _ := issuance.GetSource(sdkReader{ctx.KVStore(k.storeKey)}, change)
	if !after.Paused || after.Reason != "known_spent" || after.SupplySat != before.SupplySat || after.UnissuedSat != before.UnissuedSat || after.ReserveSat != before.ReserveSat-int64(p.ChangeSat) || source.Active || source.Reason != "change" {
		t.Fatal("unknown change spend accounting", before, after, source)
	}
	if _, err := NewMsgServerImpl(k).CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); err == nil {
		t.Fatal("settled request refunded")
	}
	n, _ := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if n != 0 {
		t.Fatal("escrow restored", n)
	}
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block)); err != nil {
		t.Fatal(err)
	}
	source, _, _ = issuance.GetSource(sdkReader{ctx.KVStore(k.storeKey)}, change)
	headers, err := k.evidenceHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	spent, err := classification.FindKnownSpend(sdkReader{ctx.KVStore(k.storeKey)}, headers, types.EvidenceConfig(), change)
	if err != nil || len(spent) == 0 || source.Active {
		t.Fatal("repeat payment erased known spend", source, spent, err)
	}
}

func TestWithdrawalSettlementSDKRejectsInvalidProofWithoutEffects(t *testing.T) {
	ctx, k, r, _, permit, tx, parent := signedSettlementFixture(t)
	block := mineTx(parent, tx)
	tip := mine(block, 91)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	msg := settlementMessage(t, r.Owner, permit.ID, tx, block)
	bad := chainhash.Hash{99}
	msg.BlockHash = bad[:]
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, msg); err == nil {
		t.Fatal("unknown block accepted")
	}
	msg = settlementMessage(t, r.Owner, permit.ID, tx, block)
	msg.MerkleSiblings = [][]byte{bad[:]}
	if _, err := NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, msg); err == nil {
		t.Fatal("false merkle branch accepted")
	}
	after, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if after != before {
		t.Fatal("invalid proof moved state", before, after)
	}
	if _, ok, _ := redemption.GetSettlement(sdkReader{ctx.KVStore(k.storeKey)}, permit.ID); ok {
		t.Fatal("invalid proof committed")
	}
}

func TestWithdrawalSettlementExistingChangeRechecksCurrentDepth(t *testing.T) {
	ctx, k, r, p, _, tx, parent := signedSettlementFixture(t)
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	var op classification.Outpoint
	for i, out := range tx.TxOut {
		if bytes.Equal(out.PkScript, p.Inputs[0].Script) {
			op = classification.Outpoint{Genesis: r.Genesis, TxID: tx.TxHash(), Vout: uint32(i)}
		}
	}
	headers, err := k.evidenceHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	req, err := proof(tx, block, r.Owner).Core()
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := evidence.Verify(req, headers, types.EvidenceConfig())
	if err != nil {
		t.Fatal(err)
	}
	params, err := k.ModuleParams(ctx)
	if err != nil {
		t.Fatal(err)
	}
	writer := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	// Deliberately preload an active source and a shallow authenticated position.
	// This is a resolver unit fixture, not a way to admit shallow evidence or settle.
	// The protocol remains at its fixed isolated confirmation depth K=2.
	if _, err = evidence.StoreCandidate(writer, candidate, params.EffectiveEvidenceParams().Limits()); err != nil {
		t.Fatal(err)
	}
	if err = k.ApplyEvidenceEffects(ctx, candidate, params); err != nil {
		t.Fatal(err)
	}
	if err = issuance.RegisterControlledChange(writer, op, int64(p.ChangeSat), 5); err != nil {
		t.Fatal(err)
	}
	source, ok, err := issuance.GetSource(writer, op)
	if err != nil || !ok || !source.Active {
		t.Fatal("missing preloaded source", source, err)
	}
	if _, err = k.ResolveSpendableUTXO(ctx, op); err == nil {
		t.Fatal("existing active change bypassed current depth")
	}
	ctx = ctx.WithBlockHeight(6)
	if _, err = k.SubmitHeaders(ctx, [][]byte{raw(mine(block, 93))}); err != nil {
		t.Fatal(err)
	}
	if _, err = k.ResolveSpendableUTXO(ctx, op); err != nil {
		t.Fatal("change not selectable after depth reached", err)
	}
}

func TestWithdrawalSettlementReservedConflictStaysIsolatedAfterReorg(t *testing.T) {
	ctx, k, r, p, _, tx, parent := signedSettlementFixture(t)
	tx.TxOut[0].Value--
	block := mineTx(parent, tx)
	tip := mine(block, 94)
	ctx = ctx.WithBlockHeight(4)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(tip)}); err != nil {
		t.Fatal(err)
	}
	ctx = ctx.WithBlockHeight(5)
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner)); err != nil {
		t.Fatal(err)
	}
	before, _ := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	fork1 := mine(parent, 95)
	fork2 := mine(fork1, 96)
	fork3 := mine(fork2, 97)
	ctx = ctx.WithBlockHeight(6)
	if _, err := k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3)}); err != nil {
		t.Fatal(err)
	}
	if err := k.ReconcileSources(ctx); err != nil {
		t.Fatal(err)
	}
	w := sdkReader{ctx.KVStore(k.storeKey)}
	source, _, _ := issuance.GetSource(w, p.Inputs[0].Outpoint)
	after, _ := issuance.Summary(w)
	// The conflicting transaction's separate controlled output also becomes
	// orphaned, so its unissued reserve disappears. The original input must not
	// be restored to offset that loss.
	if source.Active || source.Reason != "known_spent" || after.ReserveSat != before.ReserveSat-int64(p.ChangeSat) || after.UnissuedSat != before.UnissuedSat-int64(p.ChangeSat) || after.SupplySat != before.SupplySat || !after.Paused {
		t.Fatal("reorg undid reserved conflict", source, before, after)
	}
	headers, err := k.evidenceHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	candidate, found, err := evidence.LoadCandidate(w, headers, types.EvidenceConfig(), p.Inputs[0].Ref)
	if err != nil || !found {
		t.Fatal(err)
	}
	if err = k.observeControlledSources(ctx, candidate); err != nil {
		t.Fatal(err)
	}
	source, _, _ = issuance.GetSource(w, p.Inputs[0].Outpoint)
	if source.Active || source.Reason != "known_spent" {
		t.Fatal("repeat observation erased withdrawal conflict", source)
	}
	if _, err = NewMsgServerImpl(k).CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); err == nil {
		t.Fatal("reserved conflict refunded authorized request")
	}
}
