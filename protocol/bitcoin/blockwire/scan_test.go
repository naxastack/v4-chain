package blockwire

import (
	"bytes"
	"crypto/sha256"
	"github.com/btcsuite/btcd/wire"
	"math/rand"
	"testing"
)

func differentialFixture(t *testing.T) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(27))
	var b wire.MsgBlock
	for i := 0; i < 100; i++ {
		tx := wire.NewMsgTx(int32(1 + i%2))
		for j := 0; j < 1+rng.Intn(4); j++ {
			in := wire.NewTxIn(&wire.OutPoint{Index: uint32(i + j)}, bytes.Repeat([]byte{1}, rng.Intn(40)), nil)
			if i%2 == 0 {
				in.Witness = wire.TxWitness{nil, bytes.Repeat([]byte{2}, rng.Intn(40))}
			}
			tx.AddTxIn(in)
		}
		for j := 0; j < 1+rng.Intn(5); j++ {
			tx.AddTxOut(wire.NewTxOut(int64(j), bytes.Repeat([]byte{3}, rng.Intn(40))))
		}
		b.AddTransaction(tx)
	}
	var raw bytes.Buffer
	if e := b.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	return raw.Bytes()
}
func TestScanDifferentialAndTruncations(t *testing.T) {
	raw := differentialFixture(t)
	var b wire.MsgBlock
	if e := b.Deserialize(bytes.NewReader(raw)); e != nil {
		t.Fatal(e)
	}
	_, count, e := Scan(raw, func(tx Transaction) error {
		want := b.Transactions[tx.Index]
		var body bytes.Buffer
		_ = want.SerializeNoWitness(&body)
		if tx.ID != want.TxHash() || tx.Digest != sha256.Sum256(body.Bytes()) || int(tx.Size) != body.Len() {
			t.Fatal("non-witness identity differs from btcd")
		}
		return nil
	})
	if e != nil || int(count) != len(b.Transactions) {
		t.Fatal(count, e)
	}
	for i := 0; i < len(raw); i++ {
		if _, _, e := Scan(raw[:i], nil); e == nil {
			t.Fatalf("accepted truncation %d", i)
		}
	}
	for _, tx := range b.Transactions {
		var encoded bytes.Buffer
		_ = tx.Serialize(&encoded)
		if e := ValidateTransaction(encoded.Bytes()); e != nil {
			t.Fatal(e)
		}
		if e := ValidateTransaction(append(encoded.Bytes(), 0)); e == nil {
			t.Fatal("trailing transaction bytes")
		}
	}
	if _, _, e := Scan(append(raw, 0), nil); e == nil {
		t.Fatal("trailing block bytes")
	}
	// A noncanonical block count is rejected by the shared btcd CompactSize reader.
	bad := append(bytes.Clone(raw[:80]), 0xfd, 100, 0)
	bad = append(bad, raw[81:]...)
	if _, _, e := Scan(bad, nil); e == nil {
		t.Fatal("noncanonical count")
	}
}
func FuzzScanAgreesWithWire(f *testing.F) {
	var b wire.MsgBlock
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, wire.TxWitness{[]byte{1}}))
	tx.AddTxOut(wire.NewTxOut(1, nil))
	b.AddTransaction(tx)
	var raw bytes.Buffer
	_ = b.Serialize(&raw)
	f.Add(raw.Bytes())
	f.Add([]byte{0})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 8192 {
			return
		}
		var got []Transaction
		_, count, e := Scan(raw, func(tx Transaction) error { got = append(got, tx); return nil })
		if e != nil {
			return
		}
		var decoded wire.MsgBlock
		if e = decoded.Deserialize(bytes.NewReader(raw)); e != nil {
			t.Fatal("scanner accepted wire rejection", e)
		}
		if int(count) != len(decoded.Transactions) {
			t.Fatal("count mismatch")
		}
		for i, tx := range decoded.Transactions {
			var body bytes.Buffer
			_ = tx.SerializeNoWitness(&body)
			if got[i].ID != tx.TxHash() || got[i].Digest != sha256.Sum256(body.Bytes()) {
				t.Fatal("identity mismatch")
			}
		}
	})
}
