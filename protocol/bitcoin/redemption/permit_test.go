package redemption

import (
	"bytes"
	"encoding/binary"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"runtime"
	"sort"
	"testing"
)

func (m memory) ForEach(prefix []byte, f func([]byte, []byte) error) error {
	keys := []string{}
	for k := range m {
		if bytes.HasPrefix([]byte(k), prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if e := f([]byte(k), bytes.Clone(m[k])); e != nil {
			return e
		}
	}
	return nil
}
func plannedFixture(t *testing.T) (memory, Request, Plan) {
	t.Helper()
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	m := memory{}
	if e = atomic(m, func(w kv.Writer) error {
		if _, _, e := CreateLocked(w, r, func() error { return nil }); e != nil {
			return e
		}
		return ReservePlan(w, r.ID, p)
	}); e != nil {
		t.Fatal(e)
	}
	r, _, _ = GetRequest(m, r.ID)
	return m, r, p
}
func TestPermitIrrevocableAndIdempotent(t *testing.T) {
	m, r, p := plannedFixture(t)
	var permit SignPermit
	e := atomic(m, func(w kv.Writer) error { var e error; permit, e = Authorize(w, r.ID, p.ID, 2, 3); return e })
	if e != nil {
		t.Fatal(e)
	}
	if n, e := RootUnsigned(m, permit.RootID); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	old := permit
	if e = atomic(m, func(w kv.Writer) error { var e error; permit, e = Authorize(w, r.ID, p.ID, 2, 3); return e }); e != nil || old != permit {
		t.Fatal("duplicate authorization", e)
	}
	if e = atomic(m, func(w kv.Writer) error {
		return Cancel(w, r.ID, r.Owner, func() error { t.Fatal("refund after permit"); return nil })
	}); e == nil {
		t.Fatal("authorized refund")
	}
	if e = atomic(m, func(w kv.Writer) error { return Revoke(w, r.ID, r.Owner) }); e == nil {
		t.Fatal("authorized revoke")
	}
	if e = ValidateState(m); e != nil {
		t.Fatal("authorized audit", e)
	}
	totals, _ := GetTotals(m)
	if totals.LockedSat != r.GrossSat {
		t.Fatal("liability lost")
	}
}
func TestAttemptBindingAndRetryBudget(t *testing.T) {
	m, r, p := plannedFixture(t)
	permit, e := Authorize(m, r.ID, p.ID, 2, 3)
	if e != nil {
		t.Fatal(e)
	}
	member := func(slot uint16) bool { return slot >= 1 && slot <= 3 }
	a, e := StartSignAttempt(m, r.ID, []uint16{1, 2}, 4, member)
	if e != nil {
		t.Fatal(e)
	}
	if len(a.SessionIDs) != len(p.Inputs) || a.SessionIDs[0] == ([32]byte{}) {
		t.Fatal("missing sessions")
	}
	if _, e = StartSignAttempt(m, r.ID, []uint16{1, 2}, 5, member); e == nil {
		t.Fatal("overlapping attempt")
	}
	if _, e = StartSignAttempt(m, r.ID, []uint16{2, 1}, 104, member); e == nil {
		t.Fatal("unsorted signers")
	}
	if _, e = StartSignAttempt(m, r.ID, []uint16{1, 4}, 104, member); e == nil {
		t.Fatal("nonmember")
	}
	b, e := StartSignAttempt(m, r.ID, []uint16{1, 3}, 104, member)
	if e != nil || b.SessionIDs[0] == a.SessionIDs[0] {
		t.Fatal("nonce session reuse", e)
	}
	if _, e = StartSignAttempt(m, r.ID, []uint16{1, 2}, 204, member); e != nil {
		t.Fatal(e)
	}
	if _, e = StartSignAttempt(m, r.ID, []uint16{1, 2}, 304, member); e == nil {
		t.Fatal("unbounded retries")
	}
	if n, _ := RootUnsigned(m, permit.RootID); n != 1 {
		t.Fatal("attempt changed liability")
	}
	if e = ValidateState(m); e != nil {
		t.Fatal(e)
	}
}
func TestPermitContractAndWriteFailure(t *testing.T) {
	for n := 1; n <= 7; n++ {
		m, r, p := plannedFixture(t)
		before := len(m)
		e := atomic(m, func(w kv.Writer) error { _, e := Authorize(&failWriter{Writer: w, n: n}, r.ID, p.ID, 2, 3); return e })
		if e == nil || len(m) != before {
			t.Fatalf("write %d did not roll back: %v", n, e)
		}
	}
	m, r, p := plannedFixture(t)
	wrong := p.ID
	wrong[0] ^= 1
	if _, e := Authorize(m, r.ID, wrong, 2, 3); e == nil {
		t.Fatal("wrong plan")
	}
	if _, e := Authorize(m, r.ID, p.ID, 2, p.Expiry); e == nil {
		t.Fatal("expired permit")
	}
	c := SigningContract{Version: 2, Request: r, Plan: p}
	if e := ValidateSigningContract(c); e != nil {
		t.Fatal(e)
	}
	c.Plan.Inputs = cloneInputs(p.Inputs)
	c.Plan.Inputs[0].Path[1]++
	if e := ValidateSigningContract(c); e == nil {
		t.Fatal("path tamper")
	}
	if _, e := VerifySignedTransaction(SigningContract{Version: 2, Request: r, Plan: p}, bytes.Clone(p.UnsignedTx)); e == nil {
		t.Fatal("unsigned result")
	}
}

// Independent single-key signatures here validate the payment/state contract.
// Real threshold protocol execution belongs to the node integration fixture.
func TestSignedMultiInputStateAndCorruption(t *testing.T) {
	for _, count := range []int{1, 2, 16} {
		t.Run(fmtCount(count), func(t *testing.T) {
			r, u := fixture()
			r.MaxFeeSat = 2000
			keys := make([]*btcec.PrivateKey, count)
			in := make([]UTXO, count)
			for i := range in {
				seed := make([]byte, 32)
				seed[31] = byte(i + 1)
				keys[i], _ = btcec.PrivKeyFromBytes(seed)
				script, e := txscript.PayToTaprootScript(txscript.ComputeTaprootKeyNoScript(keys[i].PubKey()))
				if e != nil {
					t.Fatal(e)
				}
				in[i] = cloneInputs(u)[0]
				in[i].Script = script
				in[i].Path[1] = uint32(i + 1)
				in[i].Outpoint.TxID[0] = byte(i + 1)
				in[i].Ref.TxID = in[i].Outpoint.TxID
				in[i].AmountSat = 15000/uint64(count) + 1000
			}
			p, e := BuildUnsignedPlan(r, in, 1, 2)
			if e != nil {
				t.Fatal(e)
			}
			m := memory{}
			if _, _, e = CreateLocked(m, r, func() error { return nil }); e != nil {
				t.Fatal(e)
			}
			if e = ReservePlan(m, r.ID, p); e != nil {
				t.Fatal(e)
			}
			permit, e := Authorize(m, r.ID, p.ID, 2, 3)
			if e != nil {
				t.Fatal(e)
			}
			var tx wire.MsgTx
			if e = tx.Deserialize(bytes.NewReader(p.UnsignedTx)); e != nil {
				t.Fatal(e)
			}
			fetch := txscript.NewMultiPrevOutFetcher(nil)
			for _, utxo := range p.Inputs {
				fetch.AddPrevOut(wire.OutPoint{Hash: utxo.Outpoint.TxID, Index: utxo.Outpoint.Vout}, wire.NewTxOut(int64(utxo.AmountSat), utxo.Script))
			}
			hashes := txscript.NewTxSigHashes(&tx, fetch)
			for i, input := range p.Inputs {
				key := keys[int(input.Outpoint.TxID[0])-1]
				sig, e := txscript.RawTxInTaprootSignature(&tx, hashes, i, int64(input.AmountSat), input.Script, nil, txscript.SigHashDefault, key)
				if e != nil {
					t.Fatal(e)
				}
				tx.TxIn[i].Witness = wire.TxWitness{sig}
			}
			var raw bytes.Buffer
			if e = tx.Serialize(&raw); e != nil {
				t.Fatal(e)
			}
			bad := bytes.Clone(raw.Bytes())
			bad[len(bad)-8] ^= 1
			if _, e = SubmitSigned(m, r.ID, bad, 4); e == nil {
				t.Fatal("bad signature accepted")
			}
			for failAt := 1; failAt <= 5; failAt++ {
				before := len(m)
				e := atomic(m, func(w kv.Writer) error {
					_, e := SubmitSigned(&failWriter{Writer: w, n: failAt}, r.ID, raw.Bytes(), 4)
					return e
				})
				if e == nil || len(m) != before {
					t.Fatalf("signed write %d partial state: %v", failAt, e)
				}
			}
			signed, e := SubmitSigned(m, r.ID, raw.Bytes(), 4)
			if e != nil {
				t.Fatal(e)
			}
			if n, e := RootUnsigned(m, permit.RootID); e != nil || n != 0 {
				t.Fatal(n, e)
			}
			again, e := SubmitSigned(m, r.ID, raw.Bytes(), 5)
			if e != nil || again.AcceptedHeight != signed.AcceptedHeight {
				t.Fatal("non-idempotent result", e)
			}
			if e = ValidateState(m); e != nil {
				t.Fatal("signed audit", e)
			}
			if count == 2 {
				dir := t.TempDir()
				db, e := leveldb.Open(dir)
				if e != nil {
					t.Fatal(e)
				}
				if e = db.Update(func(w kv.Writer) error {
					for k, v := range m {
						if e := w.Put([]byte(k), v); e != nil {
							return e
						}
					}
					return nil
				}); e != nil {
					t.Fatal(e)
				}
				if e = db.Close(); e != nil {
					t.Fatal(e)
				}
				db, e = leveldb.Open(dir)
				if e != nil {
					t.Fatal(e)
				}
				if e = db.View(ValidateState); e != nil {
					t.Fatal("signed database reopen audit", e)
				}
				if e = db.View(func(rd kv.Reader) error {
					restored, ok, e := LoadSigned(rd, r.ID)
					if e != nil {
						return e
					}
					if !ok || !bytes.Equal(restored.SignedTx, signed.SignedTx) {
						t.Fatal("reopen changed signed contract")
					}
					return nil
				}); e != nil {
					t.Fatal(e)
				}
				if e = db.Close(); e != nil {
					t.Fatal(e)
				}
			}
			total, _ := GetTotals(m)
			if total.LockedSat != r.GrossSat {
				t.Fatal("premature settlement")
			}
			m[string(rootUnsignedKey(permit.RootID))] = []byte("1")
			if ValidateState(m) == nil {
				t.Fatal("corrupt counter accepted")
			}
		})
	}
}
func fmtCount(n int) string {
	if n == 1 {
		return "one"
	}
	if n == 2 {
		return "two"
	}
	return "sixteen"
}

func TestSignedInputCountsCannotAllocateFromUntrustedWire(t *testing.T) {
	_, r, p := plannedFixture(t)
	raw := make([]byte, 8192)
	binary.LittleEndian.PutUint32(raw[:4], 2)
	raw[4] = 0
	raw[5] = 1
	raw[6] = 0xfe
	binary.LittleEndian.PutUint32(raw[7:11], 100000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, e := VerifySignedTransaction(SigningContract{Version: 2, Request: r, Plan: p}, raw); e == nil {
		t.Fatal("forged input count accepted")
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 1<<20 {
		t.Fatalf("untrusted input count allocated %d bytes", used)
	}
}
