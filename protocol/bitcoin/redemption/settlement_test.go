package redemption

import (
	"bytes"
	"errors"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"testing"
)

type headerChain struct {
	tip evidence.HeaderView
	all map[chainhash.Hash]evidence.HeaderView
}

func (c headerChain) Lookup(hash chainhash.Hash) (evidence.HeaderView, error) {
	v, ok := c.all[hash]
	if !ok {
		return evidence.HeaderView{}, errors.New("unknown header")
	}
	return v, nil
}
func (c headerChain) AcceptedTip() (evidence.HeaderView, error) { return c.tip, nil }

func signPlan(t *testing.T, p Plan, key *btcec.PrivateKey, aux []byte) []byte {
	t.Helper()
	var tx wire.MsgTx
	if e := tx.Deserialize(bytes.NewReader(p.UnsignedTx)); e != nil {
		t.Fatal(e)
	}
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	for _, u := range p.Inputs {
		fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	}
	hashes := txscript.NewTxSigHashes(&tx, fetch)
	for i := range p.Inputs {
		digest, e := txscript.CalcTaprootSignatureHash(hashes, txscript.SigHashDefault, &tx, i, fetch)
		if e != nil {
			t.Fatal(e)
		}
		var opts []schnorr.SignOption
		if len(aux) == 32 {
			var nonce [32]byte
			copy(nonce[:], aux)
			opts = append(opts, schnorr.CustomNonce(nonce))
		}
		sig, e := schnorr.Sign(txscript.TweakTaprootPrivKey(*key, nil), digest, opts...)
		if e != nil {
			t.Fatal(e)
		}
		tx.TxIn[i].Witness = wire.TxWitness{sig.Serialize()}
	}
	var raw bytes.Buffer
	if e := tx.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	return raw.Bytes()
}
func funded(t *testing.T, amount uint64) (memory, Request, Plan, []byte, []byte, *btcec.PrivateKey) {
	t.Helper()
	r, inputs := fixture()
	u := inputs[0]
	seed := bytes.Repeat([]byte{7}, 32)
	key, _ := btcec.PrivKeyFromBytes(seed)
	script, e := txscript.PayToTaprootScript(txscript.ComputeTaprootKeyNoScript(key.PubKey()))
	if e != nil {
		t.Fatal(e)
	}
	u.Script = script
	u.AmountSat = amount
	p, e := BuildUnsignedPlan(r, []UTXO{u}, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	m := memory{}
	cfg := issuance.TestConfig()
	cfg.Enabled = true
	credit := issuance.Plan{Outpoint: u.Outpoint, Recipient: "alice", AmountSat: int64(amount), Ref: evidence.Ref{Genesis: r.Genesis, BlockHash: u.Ref.BlockHash, TxID: u.Outpoint.TxID}, RuleVersion: 1}
	if e = atomic(m, func(w kv.Writer) error {
		if _, _, e := CreateLocked(w, r, func() error { return nil }); e != nil {
			return e
		}
		if _, e = issuance.Credit(w, cfg, credit, 1, func(w kv.Writer, p issuance.Plan) error { return issuance.ConsumeMintAuthorization(w, p) }); e != nil {
			return e
		}
		if e = ReservePlan(w, r.ID, p); e != nil {
			return e
		}
		if _, e = Authorize(w, r.ID, p.ID, 2, 3); e != nil {
			return e
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	first := signPlan(t, p, key, bytes.Repeat([]byte{1}, 32))
	second := signPlan(t, p, key, bytes.Repeat([]byte{2}, 32))
	return m, r, p, first, second, key
}
func chainAt(raw []byte, height, tip uint32) (headerChain, evidence.Request) {
	var tx wire.MsgTx
	_ = tx.Deserialize(bytes.NewReader(raw))
	block := chainhash.Hash{9}
	head := evidence.HeaderView{Hash: block, Height: height, MerkleRoot: tx.TxHash(), Canonical: true, Ready: true}
	top := evidence.HeaderView{Hash: chainhash.Hash{10}, Height: tip, Canonical: true, Ready: true}
	if tip == height {
		top = head
	}
	return headerChain{tip: top, all: map[chainhash.Hash]evidence.HeaderView{block: head, top.Hash: top}}, evidence.Request{BlockHash: block, TxIndex: 0}
}
func effects(w kv.Writer) SettleEffects {
	return SettleEffects{
		Spend: func(u UTXO) error {
			return issuance.ApplyAuthorizedInputSpend(w, u.Outpoint, int64(u.AmountSat))
		},
		Change: func(op classification.Outpoint, n uint64) error {
			return issuance.RegisterControlledChange(w, op, int64(n), 4)
		},
		Burn: func(n uint64) error { return issuance.ReduceLockedSupply(w, int64(n), 4) },
		Restore: func(op classification.Outpoint, n uint64) (bool, error) {
			source, ok, e := issuance.GetSource(w, op)
			if e != nil || !ok || source.Reason != "change" {
				return true, e
			}
			if source.Active {
				return false, nil
			}
			return false, issuance.RestoreControlledChange(w, op)
		},
	}
}
func TestSettlementProofsWitnessAndDepth(t *testing.T) {
	m, r, p, raw, other, _ := funded(t, 15000)
	permit, _, _ := LoadPermit(m, r.ID)
	view, proof := chainAt(raw, 10, 10)
	before := len(m)
	sum, _ := issuance.Summary(m)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: append(raw, 1), Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e == nil || len(m) != before {
		t.Fatal("bad proof wrote state", e)
	}
	bad := proof
	bad.BlockHash[0] ^= 1
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: bad, Depth: 2, Height: 4}, effects(w))
		return e
	}); e == nil || len(m) != before {
		t.Fatal("unknown block wrote state", e)
	}
	orphan := headerChain{tip: view.tip, all: map[chainhash.Hash]evidence.HeaderView{}}
	for k, v := range view.all {
		orphan.all[k] = v
	}
	head := orphan.all[proof.BlockHash]
	head.Canonical = false
	orphan.all[proof.BlockHash] = head
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, orphan, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e == nil || len(m) != before {
		t.Fatal("non-canonical header wrote state", e)
	}
	var shallow SettleResult
	if e := atomic(m, func(w kv.Writer) error {
		var e error
		shallow, e = Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e != nil || !shallow.IncludedOnly {
		t.Fatal(shallow, e)
	}
	if _, ok, e := LoadSigned(m, r.ID); e != nil || !ok {
		t.Fatal("short confirmation did not keep the signature", ok, e)
	}
	if got, _ := issuance.Summary(m); got.SupplySat != sum.SupplySat || got.ReserveSat != sum.ReserveSat {
		t.Fatal("short confirmation moved funds", got)
	}
	if phase, e := Phase(m, permit.ID, func(chainhash.Hash) bool { return true }, 10, 2); e != nil || phase != PhaseIncluded {
		t.Fatal(phase, e)
	}
	if phase, e := Phase(m, permit.ID, func(chainhash.Hash) bool { return false }, 10, 2); e != nil || phase != PhaseAwaitingBitcoin {
		t.Fatal("orphan inclusion remained visible", phase, e)
	}
	deepView, _ := chainAt(raw, 10, 11)
	var settled SettleResult
	if e := atomic(m, func(w kv.Writer) error {
		var e error
		settled, e = Settle(w, deepView, SettleRequest{PermitID: permit.ID, Raw: other, Proof: proof, Depth: 2, Height: 5}, effects(w))
		return e
	}); e != nil || settled.IncludedOnly || settled.Settlement.Displaced {
		t.Fatal(settled, e)
	}
	signed, _, _ := LoadSigned(m, r.ID)
	if bytes.Equal(signed.SignedTx, other) {
		t.Fatal("alternate witness replaced the stored signature")
	}
	after, _ := issuance.Summary(m)
	if after.SupplySat != sum.SupplySat-int64(r.GrossSat) || after.ReserveSat != sum.ReserveSat-int64(r.GrossSat) || after.DeficitSat != 0 {
		t.Fatal("settlement ledger", sum, after)
	}
	again, _ := chainAt(raw, 10, 12)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, again, SettleRequest{PermitID: permit.ID, Raw: other, Proof: proof, Depth: 2, Height: 6}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if got, _ := issuance.Summary(m); got.SupplySat != after.SupplySat || got.ReserveSat != after.ReserveSat {
		t.Fatal("replay burned again", got)
	}
	var tx wire.MsgTx
	_ = tx.Deserialize(bytes.NewReader(raw))
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{99}}, nil, nil))
	var foreign bytes.Buffer
	_ = tx.Serialize(&foreign)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, deepView, SettleRequest{PermitID: permit.ID, Raw: foreign.Bytes(), Proof: proof, Depth: 2, Height: 6}, effects(w))
		return e
	}); e == nil {
		t.Fatal("different transaction accepted")
	}
	if _, ok := GetCredit(m, p); ok {
		t.Fatal("change wrote a credit")
	}
	if e := ValidateState(m); e != nil {
		t.Fatal(e)
	}
}
func GetCredit(m memory, p Plan) (issuance.CreditRecord, bool) {
	index, _, _ := changeVout(p)
	op := classification.Outpoint{Genesis: p.Inputs[0].Outpoint.Genesis, TxID: mustID(p.UnsignedTx), Vout: index}
	c, ok, _ := issuance.GetCredit(m, op)
	return c, ok
}
func mustID(raw []byte) chainhash.Hash { id, _ := UnsignedTxID(raw); return id }
func TestZeroChangeAndChangeRespend(t *testing.T) {
	m, r, _, raw, _, _ := funded(t, 10000)
	permit, _, _ := LoadPermit(m, r.ID)
	view, proof := chainAt(raw, 10, 11)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	p, _, _ := GetPlan(m, r.ID, 1)
	if p.ChangeSat != 0 {
		t.Fatal("expected no change")
	}
	sum, _ := issuance.Summary(m)
	if sum.SupplySat != 0 || sum.ReserveSat != 0 {
		t.Fatal(sum)
	}
	m2, _, p2, raw2, _, _ := funded(t, 15000)
	permit2, _, _ := LoadPermit(m2, p2.RequestID)
	view2, proof2 := chainAt(raw2, 10, 11)
	if e := atomic(m2, func(w kv.Writer) error {
		_, e := Settle(w, view2, SettleRequest{PermitID: permit2.ID, Raw: raw2, Proof: proof2, Depth: 2, Height: 4}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	index, _, _ := changeVout(p2)
	op := classification.Outpoint{Genesis: p2.Inputs[0].Outpoint.Genesis, TxID: mustID(p2.UnsignedTx), Vout: index}
	source, ok, _ := issuance.GetSource(m2, op)
	if !ok || source.Credited || source.Reason != "change" || !source.Active {
		t.Fatal(source, ok)
	}
	if e := issuance.ApplyAuthorizedInputSpend(m2, op, source.AmountSat); e != nil {
		t.Fatal(e)
	}
	spent, _, _ := issuance.GetSource(m2, op)
	if spent.Active {
		t.Fatal("change spend left the source selectable")
	}
	sum, _ = issuance.Summary(m2)
	if sum.SupplySat != 5000 || sum.ReserveSat != 0 || sum.UnissuedSat != 0 {
		t.Fatal("change respend changed issuance", sum)
	}
}
func TestDisplacementKeepsBurnAndRestoresChangeOnce(t *testing.T) {
	m, r, p, raw, _, _ := funded(t, 15000)
	permit, _, _ := LoadPermit(m, r.ID)
	view, proof := chainAt(raw, 10, 11)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	burned, _ := issuance.Summary(m)
	if e := Displace(m, permit.ID, proof.BlockHash, func(op classification.Outpoint) error {
		return issuance.ReleaseControlledChange(m, op, "settlement_displaced")
	}); e != nil {
		t.Fatal(e)
	}
	if e := Displace(m, permit.ID, proof.BlockHash, func(op classification.Outpoint) error {
		t.Fatal("second displacement")
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	moved, _ := issuance.Summary(m)
	if moved.SupplySat != burned.SupplySat || moved.ReserveSat != burned.ReserveSat-int64(p.ChangeSat) || !moved.Paused || moved.Reason != "settlement_displaced" {
		t.Fatal(moved, burned)
	}
	if phase, _ := Phase(m, permit.ID, func(chainhash.Hash) bool { return false }, 11, 2); phase != PhaseRestricted {
		t.Fatal(phase)
	}
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 6}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	restored, _ := issuance.Summary(m)
	if restored.SupplySat != burned.SupplySat || restored.ReserveSat != burned.ReserveSat || restored.Paused {
		t.Fatal("restore minted or burned", restored)
	}
}
func TestScannerRecognizesReservedPayment(t *testing.T) {
	m, r, p, _, _, _ := funded(t, 15000)
	txid, _ := UnsignedTxID(p.UnsignedTx)
	if _, _, ok, e := ReservedPlan(m, txid); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if e := atomic(m, func(w kv.Writer) error { return Revoke(w, r.ID, r.Owner) }); e == nil {
		t.Fatal("authorized plan revoked")
	}
	var other chainhash.Hash
	other[0] = 9
	if _, _, ok, _ := ReservedPlan(m, other); ok {
		t.Fatal("unrelated txid matched")
	}
}
func TestSettlementEffectFailureRollsBack(t *testing.T) {
	m, r, _, raw, _, _ := funded(t, 15000)
	permit, _, _ := LoadPermit(m, r.ID)
	view, proof := chainAt(raw, 10, 11)
	before := len(m)
	sum, _ := issuance.Summary(m)
	if e := atomic(m, func(w kv.Writer) error {
		fx := effects(w)
		fx.Burn = func(uint64) error { return errors.New("burn failed") }
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, fx)
		return e
	}); e == nil || len(m) != before {
		t.Fatal("failed burn committed", e, len(m), before)
	}
	got, _ := issuance.Summary(m)
	if got.SupplySat != sum.SupplySat || got.ReserveSat != sum.ReserveSat {
		t.Fatal("failed burn moved funds", got)
	}
	if _, ok, _ := GetSettlement(m, permit.ID); ok {
		t.Fatal("failed burn wrote a settlement")
	}
	if _, ok, _ := GetInclusion(m, permit.ID); ok {
		t.Fatal("failed burn kept an inclusion")
	}
	if _, ok, _ := LoadSigned(m, r.ID); ok {
		t.Fatal("failed burn kept a signature")
	}
}
func TestSpentChangeStaysDisplaced(t *testing.T) {
	m, r, _, raw, _, _ := funded(t, 15000)
	permit, _, _ := LoadPermit(m, r.ID)
	view, proof := chainAt(raw, 10, 11)
	if e := atomic(m, func(w kv.Writer) error {
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, effects(w))
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e := Displace(m, permit.ID, proof.BlockHash, func(op classification.Outpoint) error {
		return issuance.ReleaseControlledChange(m, op, "settlement_displaced")
	}); e != nil {
		t.Fatal(e)
	}
	moved, _ := issuance.Summary(m)
	if e := atomic(m, func(w kv.Writer) error {
		fx := effects(w)
		fx.Restore = func(classification.Outpoint, uint64) (bool, error) { return true, nil }
		_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 6}, fx)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	settlement, ok, _ := GetSettlement(m, permit.ID)
	got, _ := issuance.Summary(m)
	if !ok || !settlement.Displaced || got.SupplySat != moved.SupplySat || got.ReserveSat != moved.ReserveSat || !got.Paused {
		t.Fatal("spent change was restored", settlement, got)
	}
}
