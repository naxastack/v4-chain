package noderuntime

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type forkSource struct {
	hashes []chainhash.Hash
	raw    map[chainhash.Hash][]byte
}

func (s *forkSource) Hash(ctx context.Context, h int64) (chainhash.Hash, error) {
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	if h < 0 || h >= int64(len(s.hashes)) {
		return chainhash.Hash{}, errors.New("unavailable height")
	}
	return s.hashes[h], nil
}
func (s *forkSource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	b, ok := s.raw[h]
	if !ok {
		return nil, errors.New("unavailable block")
	}
	return bytes.Clone(b), nil
}
func forkChild(parent chainhash.Hash, nonce uint32) *wire.MsgBlock {
	tx := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].Copy()
	tx.LockTime = nonce
	b := &wire.MsgBlock{Header: chaincfg.RegressionNetParams.GenesisBlock.Header, Transactions: []*wire.MsgTx{tx}}
	b.Header.PrevBlock = parent
	b.Header.MerkleRoot = tx.TxHash()
	b.Header.Nonce = nonce
	return b
}
func forkRaw(t *testing.T, b *wire.MsgBlock) []byte {
	t.Helper()
	var raw bytes.Buffer
	if e := b.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	return raw.Bytes()
}

// Structural blocks test publication ordering, not proof of work/UTXO validity.
func TestUnacceptedForkCanPublishHeadersWithoutSwitchingBusinessHistory(t *testing.T) {
	cfg := store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 2000, MaxBytes: 8 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}}
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	g := chaincfg.RegressionNetParams.GenesisBlock
	a := forkChild(g.BlockHash(), 1)
	old := forkChild(a.BlockHash(), 2)
	fresh := forkChild(a.BlockHash(), 3)
	tip := forkChild(fresh.BlockHash(), 4)
	s := &forkSource{hashes: []chainhash.Hash{g.BlockHash(), a.BlockHash(), fresh.BlockHash(), tip.BlockHash()}, raw: map[chainhash.Hash][]byte{}}
	for _, b := range []*wire.MsgBlock{g, a, old, fresh, tip} {
		s.raw[b.BlockHash()] = forkRaw(t, b)
	}
	d, e := newDriver(db, s, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	revision := func() uint64 {
		var r uint64
		if e := db.View(func(v store.View) error { r = v.Revision; return nil }); e != nil {
			t.Fatal(e)
		}
		return r
	}
	for height, b := range []*wire.MsgBlock{g, a, old} {
		_, e = d.history.AppendStaged(revision(), uint32(height), b.BlockHash(), s.raw[b.BlockHash()], func(tx *store.Tx, h uint32, hash chainhash.Hash, header []byte) error {
			item, e := outbox.HeaderItem(g.BlockHash(), int64(h), hash, header)
			if e != nil {
				return e
			}
			_, e = outbox.Stage(tx, "observer", []outbox.Item{item})
			return e
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	p := driverPage()
	oldHash := old.BlockHash()
	p.Tip = registry.Point{Height: 2, Hash: oldHash[:]}
	index, e := registry.NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	targetHash := tip.BlockHash()
	target := registry.Point{Height: 3, Hash: targetHash[:]}
	for n := 0; n < 4; n++ {
		result, e := d.step(context.Background(), index, target)
		if e != nil {
			t.Fatal("new branch headers cannot reach D11 while its old tip is not aligned", e)
		}
		if result.Phase != "waiting_accepted_fork" || result.Covered || result.Assembled || result.HeartbeatReady {
			t.Fatal("fork prematurely authorized business", result)
		}
	}
	if next, e := d.history.Next(); e != nil || next != 3 {
		t.Fatal("business prefix changed before chain acceptance", next, e)
	}
	if hash, e := d.history.Hash(context.Background(), 2); e != nil || hash != oldHash {
		t.Fatal(hash, e)
	}
	for height, b := range map[int64]*wire.MsgBlock{2: fresh, 3: tip} {
		raw := s.raw[b.BlockHash()]
		item, e := outbox.HeaderItem(g.BlockHash(), height, b.BlockHash(), raw[:80])
		if e != nil {
			t.Fatal(e)
		}
		if e = db.View(func(v store.View) error {
			invalid, e := outbox.CheckWorkFrom(v, "observer", item)
			if e != nil {
				return e
			}
			if invalid {
				t.Fatal("new branch header invalidated")
			}
			cached, e := history.ReadBlockFrom(v, b.BlockHash())
			if e != nil {
				return e
			}
			if !bytes.Equal(cached, raw) {
				t.Fatal("header without full immutable source block")
			}
			return nil
		}); e != nil {
			t.Fatal(e)
		}
	}
	// Only after the fixed accepted tip changes may the normal atomic recovery
	// switch business references and resume fact/candidate assembly.
	p.Snapshot.Height = 2
	p.Snapshot.BlockID = bytes.Repeat([]byte{9}, 32)
	p.Tip = target
	index, e = registry.NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	for n := 0; n < 12; n++ {
		if _, e = d.step(context.Background(), index, target); e != nil {
			t.Fatal(e)
		}
	}
	if hash, e := d.history.Hash(context.Background(), 2); e != nil || hash != fresh.BlockHash() {
		t.Fatal("accepted fork did not resume", hash, e)
	}
	if _, e = d.history.Block(context.Background(), oldHash); e != nil {
		t.Fatal("old evidence erased", e)
	}
}
