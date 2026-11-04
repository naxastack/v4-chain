package history

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

func config() store.Config {
	return store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 100, MaxBytes: 1 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 18, MaxBatchOps: 100}}
}
func raw(t *testing.T, b *wire.MsgBlock) []byte {
	t.Helper()
	var v bytes.Buffer
	if e := b.Serialize(&v); e != nil {
		t.Fatal(e)
	}
	return v.Bytes()
}
func child(parent chainhash.Hash, n uint32) *wire.MsgBlock {
	tx := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].Copy()
	tx.LockTime = n
	b := &wire.MsgBlock{Header: chaincfg.RegressionNetParams.GenesisBlock.Header, Transactions: []*wire.MsgTx{tx}}
	b.Header.PrevBlock = parent
	b.Header.MerkleRoot = tx.TxHash()
	b.Header.Nonce = n
	return b
}
func TestPrefixReopenForkAndPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, config())
	if e != nil {
		t.Fatal(e)
	}
	h, e := New(db)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock
	if _, e = h.Append(0, 0, g.BlockHash(), raw(t, g)); e != nil {
		t.Fatal(e)
	}
	a := child(g.BlockHash(), 1)
	if _, e = h.Append(1, 1, a.BlockHash(), raw(t, a)); e != nil {
		t.Fatal(e)
	}
	if _, e = h.Append(2, 3, a.BlockHash(), raw(t, a)); e == nil {
		t.Fatal("gap accepted")
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path, config())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h, e = New(db)
	if e != nil {
		t.Fatal(e)
	}
	got, e := h.LocateBefore(context.Background(), a.Transactions[0].TxHash(), 2, 0)
	if e != nil || got.Height != 1 {
		t.Fatal(got, e)
	}
	if _, e = h.Rewind(2, 1); e != nil {
		t.Fatal(e)
	}
	b := child(g.BlockHash(), 2)
	if _, e = h.Append(3, 1, b.BlockHash(), raw(t, b)); e != nil {
		t.Fatal(e)
	}
	if _, e = h.LocateBefore(context.Background(), a.Transactions[0].TxHash(), 2, 0); e == nil {
		t.Fatal("old branch selected")
	}
	if data, e := h.Block(context.Background(), a.BlockHash()); e != nil || !bytes.Equal(data, raw(t, a)) {
		t.Fatal("old proof lost", e)
	}
	if _, e = h.Append(0, 2, b.BlockHash(), raw(t, b)); !errors.Is(e, store.ErrConflict) {
		t.Fatal(e)
	}
}
func TestAtomicFailureAndRecoveryAudit(t *testing.T) {
	c := config()
	c.Limits.MaxBatchOps = 1
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), c)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h, e := New(db)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock
	if _, e = h.Append(0, 0, g.BlockHash(), raw(t, g)); !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	if n, e := h.Next(); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	db2, e := store.Open(filepath.Join(t.TempDir(), "db"), config())
	if e != nil {
		t.Fatal(e)
	}
	defer db2.Close()
	h, e = New(db2)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.Append(0, 0, g.BlockHash(), raw(t, g)); e != nil {
		t.Fatal(e)
	}
	if _, e = db2.Update(1, func(tx *store.Tx) error { return tx.Delete(blockKey(g.BlockHash())) }); e != nil {
		t.Fatal(e)
	}
	if _, e = New(db2); e == nil {
		t.Fatal("missing prefix data accepted")
	}
}

type fixture struct {
	data    []byte
	hash    chainhash.Hash
	reads   int
	change  bool
	missing bool
}

func (f *fixture) Hash(ctx context.Context, _ int64) (chainhash.Hash, error) {
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	f.reads++
	if f.change && f.reads > 1 {
		return chainhash.Hash{9}, nil
	}
	return f.hash, nil
}
func (f *fixture) Block(context.Context, chainhash.Hash) ([]byte, error) {
	if f.missing {
		return nil, errors.New("unavailable")
	}
	return f.data, nil
}
func TestExtendRechecksSourceAndNeverSkips(t *testing.T) {
	for _, kind := range []string{"missing", "moving", "cancel", "valid"} {
		t.Run(kind, func(t *testing.T) {
			db, e := store.Open(filepath.Join(t.TempDir(), "db"), config())
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			h, e := New(db)
			if e != nil {
				t.Fatal(e)
			}
			g := chaincfg.RegressionNetParams.GenesisBlock
			f := &fixture{data: raw(t, g), hash: g.BlockHash(), missing: kind == "missing", change: kind == "moving"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel" {
				cancel()
			}
			_, e = h.Extend(ctx, f)
			if (e == nil) != (kind == "valid") {
				t.Fatal(e)
			}
			n, e := h.Next()
			if e != nil || (n == 1) != (kind == "valid") {
				t.Fatal(n, e)
			}
			if kind == "valid" {
				f.hash = chainhash.Hash{7}
				if _, e = h.Extend(ctx, f); !errors.Is(e, ErrReorg) {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestDuplicateIDsRetainPositionsButRefuseGuess(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), config())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h, e := New(db)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock
	if _, e = h.Append(0, 0, g.BlockHash(), raw(t, g)); e != nil {
		t.Fatal(e)
	}
	b := child(g.BlockHash(), 0)
	if _, e = h.Append(1, 1, b.BlockHash(), raw(t, b)); e != nil {
		t.Fatal(e)
	}
	if _, e = h.LocateBefore(context.Background(), g.Transactions[0].TxHash(), 2, 0); !errors.Is(e, ErrHistory) {
		t.Fatal("ambiguous history guessed", e)
	}
	if _, e = h.LocateBefore(context.Background(), g.Transactions[0].TxHash(), 1, 0); e != nil {
		t.Fatal(e)
	}
}
