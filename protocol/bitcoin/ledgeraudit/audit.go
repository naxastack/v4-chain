package ledgeraudit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"

	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

type Report struct {
	Height                                                        uint64
	AppHash                                                       string
	ReserveSat, SupplySat, UnissuedSat, RestrictedSat, DeficitSat int64
	GrossIssuedSat, BurnedSat, LockedSat                          int64
	Credits, Settlements                                          uint64
	Paused                                                        bool
	Reason                                                        string
	BankTotals, PoolTotals                                        map[string]string
}

const maxMoney int64 = 21000000 * 100000000

func add(dst *int64, n int64) error {
	if n < 0 || n > maxMoney || *dst < 0 || *dst > maxMoney-n {
		return errors.New("invalid or overflowing satoshi amount")
	}
	*dst += n
	return nil
}
func amount(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok || n.Sign() < 0 || n.String() != s || n.BitLen() > 255 {
		return nil, errors.New("invalid canonical quantity")
	}
	return n, nil
}
func plus(m map[string]*big.Int, k string, n *big.Int) {
	if m[k] == nil {
		m[k] = new(big.Int)
	}
	m[k].Add(m[k], n)
}
func bridge(im image, k []byte, dst any) error {
	r, ok := im.rows["bridge/"+string(k)]
	if !ok {
		return fmt.Errorf("missing public row %x", k)
	}
	return decode(r.Value, dst)
}
func opKey(prefix string, p classification.Outpoint) []byte {
	return append([]byte(prefix), classification.OutpointKey(p)...)
}

// ReadAndAudit uses raw records as inputs; claimed summaries are compared last.
// It checks accounting/provenance relations, not a new Bitcoin SPV trust model.
func ReadAndAudit(r io.Reader) (Report, error) {
	im, e := read(r)
	if e != nil {
		return Report{}, e
	}
	return audit(im)
}
func audit(im image) (Report, error) {
	if im.header.Pool == "" {
		return Report{}, errors.New("missing pool identity")
	}
	for _, denom := range im.header.Assets {
		if _, ok := im.rows["supply/"+denom]; !ok {
			return Report{}, errors.New("missing asset supply row")
		}
	}
	out := Report{Height: im.header.Height, AppHash: im.header.AppHash, BankTotals: map[string]string{}, PoolTotals: map[string]string{}}
	var summary issuance.ReserveSummary
	_, hasSummary := im.rows["bridge/"+issuance.Prefix+"summary"]
	if hasSummary {
		if e := bridge(im, []byte(issuance.Prefix+"summary"), &summary); e != nil {
			return out, e
		}
	}
	sources := map[classification.Outpoint]issuance.Source{}
	credits := map[classification.Outpoint]issuance.CreditRecord{}
	requests := map[[32]byte]redemption.Request{}
	plans := map[[32]byte]redemption.Plan{}
	permits := map[[32]byte]redemption.SignPermit{}
	settlements := map[[32]byte]redemption.Settlement{}
	bank := map[string]*big.Int{}
	accounts := map[string]*big.Int{}
	supplies := map[string]*big.Int{}
	pools := map[string]*big.Int{}
	for _, row := range im.rows {
		switch row.Kind {
		case "bank":
			var b Balance
			if e := decode(row.Value, &b); e != nil {
				return out, e
			}
			if string(row.Key) != b.Address+"/"+b.Denom || b.Address == "" || b.Denom == "" {
				return out, errors.New("bank identity mismatch")
			}
			n, e := amount(b.Amount)
			if e != nil {
				return out, e
			}
			plus(bank, b.Denom, n)
			accounts[b.Address+"/"+b.Denom] = n
		case "supply":
			var s string
			if e := decode(row.Value, &s); e != nil {
				return out, e
			}
			n, e := amount(s)
			if e != nil {
				return out, e
			}
			supplies[string(row.Key)] = n
		case "position":
			var p Position
			if e := decode(row.Value, &p); e != nil {
				return out, e
			}
			key := fmt.Sprintf("%s/%d/%d", p.Owner, p.Number, p.AssetID)
			denom, ok := im.header.Assets[p.AssetID]
			if !ok || p.Owner == "" || p.Pool != im.header.Pool || string(row.Key) != key {
				return out, errors.New("position identity mismatch")
			}
			n, e := amount(p.Amount)
			if e != nil {
				return out, e
			}
			reserved, e := amount(p.Reserved)
			if e != nil || reserved.Cmp(n) > 0 {
				return out, errors.New("invalid reserved position")
			}
			plus(pools, p.Pool+"/"+denom, n)
		case "bridge":
			k := string(row.Key)
			switch {
			case strings.HasPrefix(k, issuance.Prefix+"source/"):
				var v issuance.Source
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if !bytes.Equal(row.Key, opKey(issuance.Prefix+"source/", v.Outpoint)) || v.AmountSat <= 0 || v.AmountSat > maxMoney || v.Outpoint.Genesis.String() != im.header.Genesis {
					return out, errors.New("invalid source")
				}
				sources[v.Outpoint] = v
			case strings.HasPrefix(k, issuance.Prefix+"credit/"):
				var v issuance.CreditRecord
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if !bytes.Equal(row.Key, opKey(issuance.Prefix+"credit/", v.Plan.Outpoint)) || v.State != "committed" || !v.MintConsumed || v.Height == 0 || v.Height > im.header.Height {
					return out, errors.New("invalid permanent credit")
				}
				credits[v.Plan.Outpoint] = v
			case strings.HasPrefix(k, redemption.Prefix+"request/"):
				var v redemption.Request
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if k != fmt.Sprintf("%srequest/%x", redemption.Prefix, v.ID) || v.ChainID != im.header.ChainID || v.Genesis.String() != im.header.Genesis || v.CreatedHeight > im.header.Height {
					return out, errors.New("invalid request identity")
				}
				requests[v.ID] = v
			case strings.HasPrefix(k, redemption.Prefix+"plan/"):
				var v redemption.Plan
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if _, ok := plans[v.ID]; ok {
					return out, errors.New("duplicate plan identity")
				}
				plans[v.ID] = v
			case strings.HasPrefix(k, redemption.Prefix+"permit/"):
				var v redemption.SignPermit
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if k != fmt.Sprintf("%spermit/%x", redemption.Prefix, v.RequestID) {
					return out, errors.New("invalid permit key")
				}
				if _, ok := permits[v.ID]; ok {
					return out, errors.New("duplicate permit identity")
				}
				permits[v.ID] = v
			case strings.HasPrefix(k, redemption.Prefix+"settlement/"):
				var v redemption.Settlement
				if e := decode(row.Value, &v); e != nil {
					return out, e
				}
				if k != fmt.Sprintf("%ssettlement/%x", redemption.Prefix, v.PermitID) || v.SettledHeight == 0 || v.SettledHeight > im.header.Height {
					return out, errors.New("invalid settlement key")
				}
				settlements[v.PermitID] = v
			}
		}
	}
	if !hasSummary && (len(sources) > 0 || len(credits) > 0 || len(settlements) > 0 || len(requests) > 0) {
		return out, errors.New("missing active ledger summary")
	}
	if e := checkProvenance(im, sources, summary.Reconciling); e != nil {
		return out, e
	}
	for op, c := range credits {
		s, ok := sources[op]
		if !ok || !s.Credited || s.Reason == "change" || s.AmountSat != c.Plan.AmountSat {
			return out, errors.New("credit source mismatch")
		}
		var id [8]byte
		binary.BigEndian.PutUint64(id[:], c.JournalID)
		var j issuance.Journal
		if e := bridge(im, append([]byte(issuance.Prefix+"journal/"), id[:]...), &j); e != nil {
			return out, e
		}
		if j.ID != c.JournalID || j.Operation != "credit" || j.Outpoint != op || j.AmountSat != c.Plan.AmountSat || j.Height != c.Height {
			return out, errors.New("credit journal mismatch")
		}
		if e := add(&out.GrossIssuedSat, c.Plan.AmountSat); e != nil {
			return out, e
		}
		out.Credits++
	}
	settledRequests := map[[32]byte]bool{}
	settledTransactions := map[[32]byte]bool{}
	spentInputs := map[classification.Outpoint]bool{}
	for id, s := range settlements {
		if settledTransactions[s.TxID] {
			return out, errors.New("duplicate permanent payment transaction")
		}
		settledTransactions[s.TxID] = true
		permit, ok := permits[id]
		req, rok := requests[permit.RequestID]
		plan, pok := plans[s.PlanID]
		if !ok || !rok || !pok || settledRequests[req.ID] || plan.RequestID != req.ID || permit.PlanID != plan.ID || req.State != redemption.Signed {
			return out, errors.New("settlement relation mismatch")
		}
		var signed redemption.SignedWithdrawal
		if e := bridge(im, []byte(fmt.Sprintf("%ssigned/%x", redemption.Prefix, req.ID)), &signed); e != nil {
			return out, e
		}
		var tx wire.MsgTx
		if len(signed.SignedTx) == 0 || len(signed.SignedTx) > 8192 || len(plan.UnsignedTx) > 4096 || len(plan.Inputs) == 0 || len(plan.Inputs) > 16 {
			return out, errors.New("payment transaction budget exceeded")
		}
		if tx.Deserialize(bytes.NewReader(signed.SignedTx)) != nil || tx.SerializeSize() != len(signed.SignedTx) || [32]byte(tx.TxHash()) != s.TxID || signed.TxID != s.TxID || signed.PermitID != id || signed.PlanID != plan.ID {
			return out, errors.New("settlement signed transaction mismatch")
		}
		var input int64
		var unsigned wire.MsgTx
		if unsigned.Deserialize(bytes.NewReader(plan.UnsignedTx)) != nil || unsigned.TxHash() != tx.TxHash() || len(tx.TxIn) != len(plan.Inputs) {
			return out, errors.New("saved plan/signed transaction mismatch")
		}
		for index, u := range plan.Inputs {
			source, ok := sources[u.Outpoint]
			if !ok || source.AmountSat < 0 || uint64(source.AmountSat) != u.AmountSat || spentInputs[u.Outpoint] || tx.TxIn[index].PreviousOutPoint.Hash != u.Outpoint.TxID || tx.TxIn[index].PreviousOutPoint.Index != u.Outpoint.Vout {
				return out, errors.New("payment input provenance or repeated spend mismatch")
			}
			spentInputs[u.Outpoint] = true
			if u.AmountSat > uint64(maxMoney) {
				return out, errors.New("invalid input")
			}
			if e := add(&input, int64(u.AmountSat)); e != nil {
				return out, e
			}
		}
		if plan.ReceiveSat > uint64(maxMoney) || plan.ChangeSat > uint64(maxMoney) || plan.FeeSat > uint64(maxMoney) || uint64(input) != plan.ReceiveSat+plan.ChangeSat+plan.FeeSat || req.GrossSat != plan.ReceiveSat+plan.FeeSat {
			return out, errors.New("payment equation mismatch")
		}
		if req.GrossSat > uint64(maxMoney) {
			return out, errors.New("invalid gross burn")
		}
		outputs := 1
		if plan.ChangeSat > 0 {
			outputs++
		}
		if len(tx.TxOut) != outputs || tx.TxOut[0].Value != int64(plan.ReceiveSat) || len(req.Script) == 0 || !bytes.Equal(tx.TxOut[0].PkScript, req.Script) {
			return out, errors.New("payment recipient output mismatch")
		}
		if plan.ChangeSat > 0 && (tx.TxOut[1].Value != int64(plan.ChangeSat) || !bytes.Equal(tx.TxOut[1].PkScript, plan.Inputs[0].Script) || s.ChangeOutpoint.Genesis.String() != im.header.Genesis || [32]byte(s.ChangeOutpoint.TxID) != s.TxID || s.ChangeOutpoint.Vout != 1) {
			return out, errors.New("payment change output mismatch")
		}
		if e := add(&out.BurnedSat, int64(req.GrossSat)); e != nil {
			return out, e
		}
		settledRequests[req.ID] = true
		out.Settlements++
		if plan.ChangeSat > 0 {
			source, ok := sources[s.ChangeOutpoint]
			if !ok || source.Reason != "change" || source.Credited || source.AmountSat != int64(plan.ChangeSat) || (s.Displaced && source.Active) {
				return out, errors.New("change settlement mismatch")
			}
		}
	}
	for op, s := range sources {
		var f classification.OutputFact
		if e := bridge(im, opKey(classification.Prefix+"output/", op), &f); e != nil {
			return out, e
		}
		if f.Outpoint != op || f.AmountSat != s.AmountSat || len(f.Script) == 0 || len(f.Positions) == 0 {
			return out, errors.New("source output mismatch")
		}
		if s.Credited {
			if _, ok := credits[op]; !ok {
				return out, errors.New("missing permanent credit")
			}
		}
		if s.Reason == "change" {
			if s.Restricted || s.Credited {
				return out, errors.New("change is not issuance")
			}
			found := false
			for _, v := range settlements {
				if v.ChangeOutpoint == op {
					found = true
					break
				}
			}
			if !found {
				return out, errors.New("change without settlement")
			}
		}
		if s.Active {
			if e := add(&out.ReserveSat, s.AmountSat); e != nil {
				return out, e
			}
			if !s.Credited && s.Reason != "change" {
				if e := add(&out.UnissuedSat, s.AmountSat); e != nil {
					return out, e
				}
				if s.Restricted {
					if e := add(&out.RestrictedSat, s.AmountSat); e != nil {
						return out, e
					}
				}
			}
		}
	}
	if out.BurnedSat > out.GrossIssuedSat {
		return out, errors.New("burn exceeds issuance")
	}
	out.SupplySat = out.GrossIssuedSat - out.BurnedSat
	for id, req := range requests {
		if req.State != redemption.Canceled && !settledRequests[id] {
			if req.GrossSat > uint64(maxMoney) {
				return out, errors.New("invalid locked amount")
			}
			if e := add(&out.LockedSat, int64(req.GrossSat)); e != nil {
				return out, e
			}
		}
	}
	for denom, n := range supplies {
		b := bank[denom]
		if b == nil {
			b = new(big.Int)
		}
		if b.Cmp(n) != 0 {
			return out, fmt.Errorf("bank balance/supply mismatch %s", denom)
		}
		out.BankTotals[denom] = n.String()
	}
	b, ok := supplies[im.header.Denom]
	if !ok || !b.IsInt64() || b.Int64() != out.SupplySat {
		return out, errors.New("independent issuance does not match bank supply")
	}
	escrow := accounts[im.header.Escrow+"/"+im.header.Denom]
	if escrow == nil {
		escrow = new(big.Int)
	}
	if !escrow.IsInt64() || escrow.Int64() != out.LockedSat {
		return out, errors.New("escrow liability mismatch")
	}
	for _, denom := range im.header.Assets {
		key := im.header.Pool + "/" + denom
		if pools[key] == nil {
			pools[key] = new(big.Int)
		}
	}
	for key, n := range pools {
		b := accounts[key]
		if b == nil {
			b = new(big.Int)
		}
		if n.Cmp(b) != 0 {
			return out, fmt.Errorf("pool position mismatch %s", key)
		}
		out.PoolTotals[key] = n.String()
	}
	if out.SupplySat+out.UnissuedSat > out.ReserveSat {
		out.DeficitSat = out.SupplySat + out.UnissuedSat - out.ReserveSat
	}
	out.Paused = summary.Paused
	out.Reason = summary.Reason
	if summary.ReserveSat != out.ReserveSat || summary.SupplySat != out.SupplySat || summary.UnissuedSat != out.UnissuedSat || summary.RestrictedSat != out.RestrictedSat || summary.DeficitSat != out.DeficitSat || summary.Credits != out.Credits {
		return out, errors.New("claimed reserve summary mismatch")
	}
	if !summary.Paused && out.ReserveSat != out.SupplySat+out.UnissuedSat {
		return out, errors.New("unpaused reserve equation mismatch")
	}
	return out, nil
}

// EncodeReport produces only public computed values, never original records.
func EncodeReport(w io.Writer, r Report) error { return json.NewEncoder(w).Encode(r) }
