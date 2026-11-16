package redemption

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"testing"
)

func TestRequestRejectMatrix(t *testing.T) {
	for _, mut := range []func(*Request){func(r *Request) { r.ClientID = [16]byte{} }, func(r *Request) { r.GrossSat = 0 }, func(r *Request) { r.GrossSat = MaxMoney + 1 }, func(r *Request) { r.Script = nil }, func(r *Request) { r.MaxFeeSat = r.GrossSat }, func(r *Request) { r.Policy.Enabled = false }, func(r *Request) { r.Genesis[0] ^= 1 }, func(r *Request) { r.Policy.TTL = 101 }} {
		r, _ := fixture()
		mut(&r)
		if ValidateRequest(r) == nil {
			t.Fatal("invalid contract accepted")
		}
	}
}
func TestMultiInputSizeDigestAndDustBoundaries(t *testing.T) {
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil || p.VSize != 154 {
		t.Fatal(p.VSize, e)
	}
	hashes, e := SigningDigests(r, p)
	if e != nil || len(hashes) != 1 || hashes[0] == ([32]byte{}) {
		t.Fatal(e)
	}
	u[0].AmountSat = r.GrossSat
	p, e = BuildUnsignedPlan(r, u, 1, 2)
	if e != nil || p.ChangeSat != 0 || p.VSize != 111 {
		t.Fatal(p, e)
	}
	for _, change := range []uint64{1, 999, 1000} {
		u[0].AmountSat = r.GrossSat + change
		p, e = BuildUnsignedPlan(r, u, 1, 2)
		if (change < 1000) != (e != nil) {
			t.Fatal(change, e)
		}
	}
	r, u = fixture()
	r.MaxFeeSat = 2000
	in := make([]UTXO, 16)
	for i := range in {
		in[i] = cloneInputs(u)[0]
		in[i].AmountSat = 1000
		in[i].Outpoint.TxID[0] = byte(i + 1)
		in[i].Ref.TxID = in[i].Outpoint.TxID
	}
	p, e = BuildUnsignedPlan(r, in, 1, 2)
	if e != nil || p.VSize != 1017 {
		t.Fatal(p.VSize, e)
	}
	m := memory{}
	if e = atomic(m, func(w kv.Writer) error {
		if _, _, e := CreateLocked(w, r, func() error { return nil }); e != nil {
			return e
		}
		return ReservePlan(w, r.ID, p)
	}); e != nil {
		t.Fatal("16-input persistent plan", e)
	}
	h, e := SigningDigests(r, p)
	if e != nil || len(h) != 16 {
		t.Fatal(e)
	}
	if _, e = BuildUnsignedPlan(r, append(in, in[0]), 1, 2); e == nil {
		t.Fatal("17 inputs")
	}
	var tx wire.MsgTx
	if e = tx.Deserialize(bytes.NewReader(p.UnsignedTx)); e != nil {
		t.Fatal(e)
	}
	if tx.HasWitness() || tx.LockTime != 0 || tx.Version != 2 || tx.TxIn[0].Sequence != ^uint32(0) {
		t.Fatal("unsafe template")
	}
	r.MaxFeeSat = p.FeeSat
	if _, e = BuildUnsignedPlan(r, in, 1, 2); e != nil {
		t.Fatal("exact maxfee", e)
	}
	r.MaxFeeSat--
	if _, e = BuildUnsignedPlan(r, in, 1, 2); e == nil {
		t.Fatal("maxfee+1")
	}
}

type failWriter struct {
	kv.Writer
	n int
}

func (w *failWriter) Put(k, v []byte) error {
	w.n--
	if w.n == 0 {
		return errors.New("injected write")
	}
	return w.Writer.Put(k, v)
}
func TestEveryCreateWriteRollsBack(t *testing.T) {
	for n := 1; n <= 4; n++ {
		m := memory{}
		r, _ := fixture()
		e := atomic(m, func(w kv.Writer) error {
			_, _, e := CreateLocked(&failWriter{w, n}, r, func() error { return w.Put([]byte("bank"), []byte("debit")) })
			return e
		})
		if e == nil || len(m) != 0 {
			t.Fatal(n, e, m)
		}
	}
}
func TestReopenAuditAndCorruption(t *testing.T) {
	dir := t.TempDir()
	db, e := leveldb.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	e = db.Update(func(w kv.Writer) error {
		if _, _, e := CreateLocked(w, r, func() error { return nil }); e != nil {
			return e
		}
		return ReservePlan(w, r.ID, p)
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = leveldb.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.View(ValidateState); e != nil {
		t.Fatal(e)
	}
	e = db.Update(func(w kv.Writer) error {
		if e := w.Delete(ReservationKey(p.Inputs[0].Outpoint)); e != nil {
			return e
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if db.View(ValidateState) == nil {
		t.Fatal("missing reservation")
	}
}
func TestOwnerAndOpenLimitsAndRevision(t *testing.T) {
	m := memory{}
	r, u := fixture()
	for i := 1; i <= 5; i++ {
		r.ClientID[0] = byte(i)
		r.ID = RequestID(r)
		e := atomic(m, func(w kv.Writer) error { _, _, e := CreateLocked(w, r, func() error { return nil }); return e })
		if (i > 4) != (e != nil) {
			t.Fatal(i, e)
		}
	}
	r, _ = fixture()
	r.ID = RequestID(r)
	for i := 0; i < 16; i++ {
		req, _, e := GetRequest(m, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		p, e := BuildUnsignedPlan(req, u, 1, 2)
		if e != nil {
			t.Fatal(i, e)
		}
		if e = atomic(m, func(w kv.Writer) error { return ReservePlan(w, r.ID, p) }); e != nil {
			t.Fatal(e)
		}
		if e = atomic(m, func(w kv.Writer) error { return Revoke(w, r.ID, r.Owner) }); e != nil {
			t.Fatal(e)
		}
	}
	req, _, _ := GetRequest(m, r.ID)
	if _, e := BuildUnsignedPlan(req, u, 1, 2); e == nil {
		t.Fatal("unbounded revisions")
	}
	m = memory{}
	for i := 0; i < 3; i++ {
		r, _ := fixture()
		r.Owner = fmt.Sprint(i)
		r.Policy.MaxOpen = 2
		r.ID = RequestID(r)
		e := atomic(m, func(w kv.Writer) error { _, _, e := CreateLocked(w, r, func() error { return nil }); return e })
		if (i == 2) != (e != nil) {
			t.Fatal("global limit", i, e)
		}
	}
}

func TestPolicyRejectsOverflowingMinimum(t *testing.T) {
	p := DefaultPolicy()
	p.MinimumOutputSat = ^uint64(0)
	if p.Validate() == nil {
		t.Fatal("overflowing minimum accepted")
	}
}

func TestSelfCommittedTransactionTamperRejected(t *testing.T) {
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	for _, mut := range []func(*wire.MsgTx){func(tx *wire.MsgTx) { tx.Version = 1 }, func(tx *wire.MsgTx) { tx.LockTime = 1 }, func(tx *wire.MsgTx) { tx.TxIn[0].Sequence-- }, func(tx *wire.MsgTx) { tx.TxOut[0].Value++ }, func(tx *wire.MsgTx) { tx.TxOut[1].PkScript[2] ^= 1 }, func(tx *wire.MsgTx) { tx.TxIn[0].Witness = wire.TxWitness{make([]byte, 64)} }} {
		q := clonePlan(p)
		var tx wire.MsgTx
		if e = tx.Deserialize(bytes.NewReader(q.UnsignedTx)); e != nil {
			t.Fatal(e)
		}
		mut(&tx)
		var out bytes.Buffer
		if e = tx.Serialize(&out); e != nil {
			t.Fatal(e)
		}
		q.UnsignedTx = out.Bytes()
		q.ID = PlanID(r, q)
		if ValidateUnsignedPlan(r, q) == nil {
			t.Fatal("self-committed tamper accepted")
		}
	}
}

func TestSixteenInputsFitPersistentRecordAtWorstHashWidths(t *testing.T) {
	r, u := fixture()
	r.MaxFeeSat = 2000
	in := make([]UTXO, 16)
	for i := range in {
		in[i] = cloneInputs(u)[0]
		in[i].AmountSat = 1000
		for j := 0; j < 32; j++ {
			in[i].Outpoint.TxID[j] = byte(200 + i)
			in[i].Ref.BlockHash[j] = 250
			in[i].RootID[j] = 240
			in[i].WalletID[j] = 240
			in[i].CommitteeHash[j] = 240
		}
		in[i].Ref.TxID = in[i].Outpoint.TxID
	}
	p, e := BuildUnsignedPlan(r, in, 1, 2)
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
		t.Fatal("supported plan cannot be persisted", e)
	}
}

func TestRequestIDIndependentGoldenAndDomainBinding(t *testing.T) {
	r, u := fixture()
	if id := RequestID(r); hex.EncodeToString(id[:]) != "b51a4936084e47fab58b85bd15ea56c5df3ce7805f9eded4d76a5af176c2e464" {
		t.Fatal("request codec changed", hex.EncodeToString(id[:]))
	}
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	for _, mut := range []func(*Request){func(r *Request) { r.Owner = "another-owner" }, func(r *Request) { r.ChainID = "another-chain" }, func(r *Request) { r.GrossSat++ }, func(r *Request) { r.PolicyVersion++ }, func(r *Request) { r.Script = bytes.Clone(r.Script); r.Script[3] ^= 1 }} {
		q := r
		mut(&q)
		if ValidateUnsignedPlan(q, p) == nil {
			t.Fatal("cross-contract reuse")
		}
	}
}

func (w *failWriter) Delete(k []byte) error {
	w.n--
	if w.n == 0 {
		return errors.New("injected delete")
	}
	return w.Writer.Delete(k)
}
func TestAuthorizedContractAndAttemptReopen(t *testing.T) {
	dir := t.TempDir()
	db, e := leveldb.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	e = db.Update(func(w kv.Writer) error {
		if _, _, e := CreateLocked(w, r, func() error { return nil }); e != nil {
			return e
		}
		if e := ReservePlan(w, r.ID, p); e != nil {
			return e
		}
		if _, e := Authorize(w, r.ID, p.ID, 2, 3); e != nil {
			return e
		}
		_, e := StartSignAttempt(w, r.ID, []uint16{1, 2}, 3, func(s uint16) bool { return s <= 3 })
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = leveldb.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.View(ValidateState); e != nil {
		t.Fatal(e)
	}
	if e = db.View(func(rd kv.Reader) error {
		a, ok, e := LatestSignAttempt(rd, r.ID)
		if e != nil {
			return e
		}
		if !ok || a.Number != 1 {
			t.Fatal("attempt lost")
		}
		c, p, e := ValidateAuthorizedContract(rd, r.ID)
		if e != nil {
			return e
		}
		if c.Request.State != AuthorizedState {
			t.Fatal("authorization lost")
		}
		if _, ok, e := GetPermitByID(rd, p.ID); e != nil || !ok {
			t.Fatal("permit index lost", e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e = db.Update(func(w kv.Writer) error {
		return Cancel(w, r.ID, r.Owner, func() error { t.Fatal("restart refunded authorization"); return nil })
	}); e == nil {
		t.Fatal("restart allowed refund")
	}
}
