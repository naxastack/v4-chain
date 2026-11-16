package redemption

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"sort"
)

func clonePlan(p Plan) Plan        { b, _ := json.Marshal(p); var q Plan; _ = json.Unmarshal(b, &q); return q }
func cloneInputs(in []UTXO) []UTXO { return clonePlan(Plan{Inputs: in}).Inputs }
func BuildUnsignedPlan(r Request, in []UTXO, rate, height uint64) (Plan, error) {
	var p Plan
	if ValidateRequest(r) != nil || r.ID != RequestID(r) || r.State != Locked || r.Revision >= 16 || height < r.CreatedHeight || height > ^uint64(0)-r.Policy.TTL || len(in) < 1 || len(in) > 16 || rate < r.Policy.MinRate || rate > r.Policy.MaxRate {
		return p, ErrInvalid
	}
	for _, u := range in {
		if !P2TR(u.Script) || len(u.Path) != 2 {
			return p, ErrInvalid
		}
	}
	in = cloneInputs(in)
	sort.Slice(in, func(i, j int) bool {
		if n := bytes.Compare(in[i].Outpoint.TxID[:], in[j].Outpoint.TxID[:]); n != 0 {
			return n < 0
		}
		return in[i].Outpoint.Vout < in[j].Outpoint.Vout
	})
	var total uint64
	tx := wire.NewMsgTx(2)
	for i, u := range in {
		if u.Outpoint.Genesis != r.Genesis || u.AmountSat == 0 || u.AmountSat > MaxMoney-total || !P2TR(u.Script) || u.RootID == ([32]byte{}) || u.WalletID == ([32]byte{}) || u.Epoch == 0 || u.CommitteeHash == ([32]byte{}) || u.Outpoint.TxID == ([32]byte{}) || u.Ref.Genesis != r.Genesis || u.Ref.TxID != u.Outpoint.TxID || u.Ref.BlockHash == ([32]byte{}) || len(u.Path) != 2 || u.Path[0] != 0 || u.Path[1] >= 1<<31 {
			return p, ErrInvalid
		}
		if i > 0 && (in[i-1].Outpoint == u.Outpoint || in[i-1].RootID != u.RootID || in[i-1].WalletID != u.WalletID || in[i-1].Epoch != u.Epoch || in[i-1].CommitteeHash != u.CommitteeHash) {
			return p, ErrInvalid
		}
		total += u.AmountSat
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, nil, nil))
	}
	if total < r.GrossSat {
		return p, ErrInvalid
	}
	change := total - r.GrossSat
	if change > 0 && change < r.Policy.MinimumOutputSat {
		return p, ErrInvalid
	}
	tx.AddTxOut(wire.NewTxOut(0, bytes.Clone(r.Script)))
	if change > 0 {
		tx.AddTxOut(wire.NewTxOut(int64(change), bytes.Clone(in[0].Script)))
	}
	for _, v := range tx.TxIn {
		v.Witness = wire.TxWitness{make([]byte, 64)}
	}
	weight := tx.SerializeSizeStripped()*3 + tx.SerializeSize()
	vs := uint64((weight + 3) / 4)
	for _, v := range tx.TxIn {
		v.Witness = nil
	}
	fee := rate * vs
	if fee > r.MaxFeeSat || fee > r.Policy.MaxFeeSat || fee >= r.GrossSat || r.GrossSat-fee < r.MinReceiveSat || r.GrossSat-fee < r.Policy.MinimumOutputSat {
		return p, ErrInvalid
	}
	tx.TxOut[0].Value = int64(r.GrossSat - fee)
	var b bytes.Buffer
	if tx.Serialize(&b) != nil || b.Len() > 4096 {
		return p, ErrLimit
	}
	p = Plan{RequestID: r.ID, Revision: r.Revision + 1, Height: height, Expiry: height + r.Policy.TTL, Inputs: in, UnsignedTx: b.Bytes(), ReceiveSat: r.GrossSat - fee, FeeSat: fee, ChangeSat: change, Rate: rate, VSize: vs, State: Planned}
	p.ID = PlanID(r, p)
	return p, nil
}
func ValidateUnsignedPlan(r Request, p Plan) error {
	q := r
	q.State = Locked
	q.Revision = p.Revision - 1
	if p.Revision == 0 || (p.State != Planned && p.State != AuthorizedState && p.State != Signed) {
		return ErrInvalid
	}
	want, e := BuildUnsignedPlan(q, p.Inputs, p.Rate, p.Height)
	if e != nil {
		return e
	}
	p.State = Planned
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(p)
	if !bytes.Equal(a, b) {
		return ErrInvalid
	}
	return nil
}
func SigningDigests(r Request, p Plan) ([][32]byte, error) {
	if e := ValidateUnsignedPlan(r, p); e != nil {
		return nil, e
	}
	var tx wire.MsgTx
	if tx.Deserialize(bytes.NewReader(p.UnsignedTx)) != nil {
		return nil, ErrInvalid
	}
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	for _, u := range p.Inputs {
		fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	}
	hashes := txscript.NewTxSigHashes(&tx, fetch)
	out := make([][32]byte, len(p.Inputs))
	for i := range out {
		b, e := txscript.CalcTaprootSignatureHash(hashes, txscript.SigHashDefault, &tx, i, fetch)
		if e != nil {
			return nil, e
		}
		copy(out[i][:], b)
	}
	return out, nil
}
