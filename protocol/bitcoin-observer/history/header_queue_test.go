package history

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// Header publication cannot wait for accepted registry tips: it is what lets
// the chain advance that tip in the first place. No registry is installed here.
func TestForwardHeaderAndHistoryShareCommit(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[fail], func(t *testing.T) {
			cfg := config()
			if fail {
				cfg.Limits.MaxBatchOps = 2
			}
			db, e := store.Open(filepath.Join(t.TempDir(), "db"), cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			h, e := New(db)
			if e != nil {
				t.Fatal(e)
			}
			g := chaincfg.RegressionNetParams.GenesisBlock
			_, e = h.AppendStaged(0, 0, g.BlockHash(), raw(t, g), func(tx *store.Tx, height uint32, hash chainhash.Hash, header []byte) error {
				item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, int64(height), hash, header)
				if e != nil {
					return e
				}
				_, e = outbox.Stage(tx, "observer", []outbox.Item{item})
				return e
			})
			if fail {
				if !errors.Is(e, store.ErrBudget) {
					t.Fatal(e)
				}
			} else if e != nil {
				t.Fatal(e)
			}
			next, e := h.Next()
			if e != nil {
				t.Fatal(e)
			}
			want := uint32(1)
			if fail {
				want = 0
			}
			if next != want {
				t.Fatal(next, want)
			}
			q, e := outbox.New(db, "observer")
			if e != nil {
				t.Fatal(e)
			}
			// Nil transport must never turn queued header work into a successful receipt.
			if e = q.ProcessOne(context.Background(), nil); e == nil {
				t.Fatal("untransported header acknowledged")
			}
			if e = db.View(func(v store.View) error {
				if fail && v.Revision != 0 {
					t.Fatal("partial commit", v.Revision)
				}
				data, e := v.Get([]byte("outbox/v1/entry/0000000000"))
				if e != nil {
					return e
				}
				if fail {
					if data != nil {
						t.Fatal("partial queued work")
					}
					return nil
				}
				var entry struct{ Item outbox.Item }
				if e = json.Unmarshal(data, &entry); e != nil {
					return e
				}
				if entry.Item.Kind != outbox.Header {
					t.Fatal("missing header", entry)
				}
				var work outbox.HeaderWork
				if e = json.Unmarshal(entry.Item.Payload, &work); e != nil {
					return e
				}
				if work.Height != 0 || work.Hash != g.BlockHash() {
					t.Fatal(work)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}
