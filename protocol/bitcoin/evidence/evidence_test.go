package evidence

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

type testHeaders map[chainhash.Hash]HeaderView

func (h testHeaders) Lookup(hash chainhash.Hash) (HeaderView, error) {
	v, ok := h[hash]
	if !ok {
		return HeaderView{}, errors.New("unknown header")
	}
	return v, nil
}
func rawTx(t *testing.T, n int64) []byte {
	t.Helper()
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{9}, Index: 0}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(n, []byte{0x51}))
	var b bytes.Buffer
	if err := tx.Serialize(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func fixture(t *testing.T) (Request, testHeaders, Config) {
	raw := rawTx(t, 1000)
	tx := new(wire.MsgTx)
	_ = tx.Deserialize(bytes.NewReader(raw))
	hash := chainhash.Hash{1}
	cfg := Config{Genesis: *chaincfg.RegressionNetParams.GenesisHash, RuleVersion: 1}
	req := Request{Genesis: cfg.Genesis, RuleVersion: 1, BlockHash: hash, RawTx: raw}
	h := testHeaders{hash: {Hash: hash, Height: 1, MerkleRoot: tx.TxHash(), Canonical: true, Ready: true}}
	return req, h, cfg
}
func TestVerifyRejectsBadContentAndUnacceptedHeaders(t *testing.T) {
	req, h, cfg := fixture(t)
	c, err := Verify(req, h, cfg)
	if err != nil || c.Ref().TxIndex != 0 {
		t.Fatal(err)
	}
	for _, kind := range []string{"trailing", "bad-root", "high-index", "wrong-rule", "wrong-genesis", "orphan", "not-ready", "too-large", "negative-value"} {
		t.Run(kind, func(t *testing.T) {
			r, heads, config := fixture(t)
			switch kind {
			case "trailing":
				r.RawTx = append(r.RawTx, 0)
			case "bad-root":
				v := heads[r.BlockHash]
				v.MerkleRoot[0] ^= 1
				heads[r.BlockHash] = v
			case "high-index":
				r.TxIndex = 1
			case "wrong-rule":
				r.RuleVersion = 2
			case "wrong-genesis":
				r.Genesis[0] ^= 1
			case "orphan":
				v := heads[r.BlockHash]
				v.Canonical = false
				heads[r.BlockHash] = v
			case "not-ready":
				v := heads[r.BlockHash]
				v.Ready = false
				heads[r.BlockHash] = v
			case "too-large":
				r.RawTx = make([]byte, MaxRawTxBytes+1)
			case "negative-value":
				r.RawTx = rawTx(t, -1)
			}
			if _, err := Verify(r, heads, config); err == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
	req.RawTx[0] ^= 1
	if bytes.Equal(c.RawTx(), req.RawTx) {
		t.Fatal("candidate aliases request")
	}
	copied := c.RawTx()
	copied[0] ^= 1
	if bytes.Equal(c.RawTx(), copied) {
		t.Fatal("candidate accessor leaks bytes")
	}
}
func TestOddLeafAliasesAreSeparateCandidatesOnly(t *testing.T) {
	req, h, cfg := fixture(t)
	tx := new(wire.MsgTx)
	_ = tx.Deserialize(bytes.NewReader(req.RawTx))
	leaf := tx.TxHash()
	left := blockchain.HashMerkleBranches(&chainhash.Hash{2}, &chainhash.Hash{3})
	right := blockchain.HashMerkleBranches(&leaf, &leaf)
	root := blockchain.HashMerkleBranches(&left, &right)
	v := h[req.BlockHash]
	v.MerkleRoot = root
	h[req.BlockHash] = v
	req.Siblings = []chainhash.Hash{leaf, left}
	for _, index := range []uint32{2, 3} {
		req.TxIndex = index
		if _, err := Verify(req, h, cfg); err != nil {
			t.Fatal(index, err)
		}
	}
	req.TxIndex = 6
	if _, err := Verify(req, h, cfg); err == nil {
		t.Fatal("unconsumed high bit accepted")
	}
}
func TestDurableCandidateBudgetRollbackAndPrevout(t *testing.T) {
	req, h, cfg := fixture(t)
	c, err := Verify(req, h, cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "db")
	db, err := leveldb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	limits := Limits{MaxRecords: 4, MaxBytes: 1 << 20, MaxPositionRefs: 4}
	if err = db.Update(func(w kv.Writer) error {
		_, e := StoreCandidate(w, c, limits)
		if e != nil {
			return e
		}
		return errors.New("abort")
	}); err == nil {
		t.Fatal("expected rollback")
	}
	if err = db.View(func(r kv.Reader) error {
		_, found, e := LoadCandidate(r, h, cfg, c.Ref())
		if found {
			t.Fatal("partial candidate")
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = db.Update(func(w kv.Writer) error {
			result, e := StoreCandidate(w, c, limits)
			if result.Duplicate != (i == 1) {
				t.Fatal("wrong idempotence")
			}
			return e
		}); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	db, err = leveldb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	beforeHash := chainhash.Hash{7}
	h[beforeHash] = HeaderView{Hash: beforeHash, Height: 2, Canonical: true, Ready: true}
	before := Position{BlockHash: beforeHash, Height: 2}
	if err = db.View(func(r kv.Reader) error {
		out, e := ResolveOutput(r, h, cfg, c.Ref(), 0, before)
		if e != nil {
			return e
		}
		if out.AmountSat != 1000 || !bytes.Equal(out.Script, []byte{0x51}) {
			t.Fatal(out)
		}
		if _, e = ResolveOutput(r, h, cfg, c.Ref(), 1, before); e == nil {
			t.Fatal("missing vout accepted")
		}
		if _, e = ResolveOutput(r, h, cfg, c.Ref(), 0, Position{BlockHash: req.BlockHash, Height: 1, TxIndex: 0}); e == nil {
			t.Fatal("future/self input accepted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	v := h[req.BlockHash]
	v.Canonical = false
	h[req.BlockHash] = v
	if err = db.View(func(r kv.Reader) error {
		if _, found, e := LoadCandidate(r, h, cfg, c.Ref()); e != nil || !found {
			t.Fatal("orphan audit lost", e)
		}
		if _, e := ResolveOutput(r, h, cfg, c.Ref(), 0, before); e == nil {
			t.Fatal("orphan used as current prevout")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestCandidateCannotBeFabricatedAndBudgetIsAtomic(t *testing.T) {
	req, h, cfg := fixture(t)
	c, err := Verify(req, h, cfg)
	if err != nil {
		t.Fatal(err)
	}
	db, err := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	small := Limits{MaxRecords: 1, MaxBytes: 1, MaxPositionRefs: 1}
	if err = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, small); return e }); err == nil {
		t.Fatal("budget ignored")
	}
	if err = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, Candidate{}, Limits{4, 1 << 20, 4}); return e }); err == nil {
		t.Fatal("fabricated candidate accepted")
	}
	if err = db.View(func(r kv.Reader) error {
		return r.ForEach([]byte("btc/evidence/"), func(_, _ []byte) error { t.Fatal("partial budget write"); return nil })
	}); err != nil {
		t.Fatal(err)
	}
}
