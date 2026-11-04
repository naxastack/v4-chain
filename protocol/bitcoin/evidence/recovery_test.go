package evidence

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

func TestWitnessVariantsDoNotCreateNewCandidate(t *testing.T) {
	req, h, cfg := fixture(t)
	tx := new(wire.MsgTx)
	_ = tx.Deserialize(bytes.NewReader(req.RawTx))
	tx.TxIn[0].Witness = wire.TxWitness{[]byte{1, 2, 3}}
	var raw bytes.Buffer
	_ = tx.Serialize(&raw)
	req.RawTx = raw.Bytes()
	first, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	tx.TxIn[0].Witness = wire.TxWitness{[]byte{99}}
	raw.Reset()
	_ = tx.Serialize(&raw)
	req.RawTx = raw.Bytes()
	second, e := Verify(req, h, cfg)
	if e != nil || first.Ref() != second.Ref() {
		t.Fatal(e)
	}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	limits := Limits{4, 1 << 20, 4}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, first, limits); return e }); e != nil {
		t.Fatal(e)
	}
	if e = db.Update(func(w kv.Writer) error {
		r, e := StoreCandidate(w, second, limits)
		if !r.Duplicate {
			t.Fatal("witness variant not duplicate")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e = db.View(func(r kv.Reader) error {
		c, found, e := LoadCandidate(r, h, cfg, first.Ref())
		if !found || !bytes.Equal(c.RawTx(), first.RawTx()) {
			t.Fatal("first audit bytes overwritten")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
func TestOddAliasRecordsCoexistAndBudgetsAreStickyConfiguration(t *testing.T) {
	req, h, cfg := fixture(t)
	tx := new(wire.MsgTx)
	_ = tx.Deserialize(bytes.NewReader(req.RawTx))
	leaf := tx.TxHash()
	left := blockchain.HashMerkleBranches(&chainhash.Hash{2}, &chainhash.Hash{3})
	right := blockchain.HashMerkleBranches(&leaf, &leaf)
	v := h[req.BlockHash]
	v.MerkleRoot = blockchain.HashMerkleBranches(&left, &right)
	h[req.BlockHash] = v
	req.Siblings = []chainhash.Hash{leaf, left}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	limits := Limits{4, 1 << 20, 4}
	for _, index := range []uint32{3, 2} {
		req.TxIndex = index
		c, e := Verify(req, h, cfg)
		if e != nil {
			t.Fatal(e)
		}
		if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, limits); return e }); e != nil {
			t.Fatal(index, e)
		}
	}
	req.TxIndex = 2
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, Limits{5, 1 << 20, 4}); return e }); !errors.Is(e, ErrState) {
		t.Fatal("configuration silently rebound", e)
	}
}
func TestMissingCandidateMetadataAndIndexFailClosed(t *testing.T) {
	for _, damage := range []string{"meta", "binding", "position", "refs"} {
		t.Run(damage, func(t *testing.T) {
			req, h, cfg := fixture(t)
			c, e := Verify(req, h, cfg)
			if e != nil {
				t.Fatal(e)
			}
			db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, Limits{4, 1 << 20, 4}); return e }); e != nil {
				t.Fatal(e)
			}
			key := metaKey
			switch damage {
			case "binding":
				key = bindingKey
			case "position":
				key = positionKey(c.Ref())
			case "refs":
				key = outrefKey(c.Ref())
			}
			if e = db.Update(func(w kv.Writer) error { return w.Delete(key) }); e != nil {
				t.Fatal(e)
			}
			if e = db.View(func(r kv.Reader) error { _, _, e := LoadCandidate(r, h, cfg, c.Ref()); return e }); e == nil {
				t.Fatal("damaged candidate accepted")
			}
		})
	}
}

type failWriter struct {
	kv.Writer
	calls int
	at    int
}

func (w *failWriter) Put(k, v []byte) error {
	w.calls++
	if w.calls == w.at {
		return errors.New("injected write failure")
	}
	return w.Writer.Put(k, v)
}
func TestBackendWriteFailureRollsBackEveryKey(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	for at := 1; at <= 5; at++ {
		db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
		if e != nil {
			t.Fatal(e)
		}
		e = db.Update(func(w kv.Writer) error {
			_, e := StoreCandidate(&failWriter{Writer: w, at: at}, c, Limits{4, 1 << 20, 4})
			return e
		})
		if e == nil {
			t.Fatal(at, "failure ignored")
		}
		if e = db.View(func(r kv.Reader) error {
			return r.ForEach([]byte("btc/evidence/"), func(_, _ []byte) error { t.Fatal(at, "partial durable key"); return nil })
		}); e != nil {
			t.Fatal(e)
		}
		_ = db.Close()
	}
}
func TestMerkleDepth32ConsumesAllIndexBits(t *testing.T) {
	leaf := chainhash.Hash{5}
	siblings := make([]chainhash.Hash, 32)
	index := uint32(1) << 31
	root := leaf
	remaining := index
	for _, s := range siblings {
		if remaining&1 == 0 {
			root = blockchain.HashMerkleBranches(&root, &s)
		} else {
			root = blockchain.HashMerkleBranches(&s, &root)
		}
		remaining >>= 1
	}
	if e := VerifyMerklePath(leaf, siblings, index, root); e != nil {
		t.Fatal(e)
	}
	if e := VerifyMerklePath(leaf, append(siblings, chainhash.Hash{}), index, root); e == nil {
		t.Fatal("33 levels accepted")
	}
}
