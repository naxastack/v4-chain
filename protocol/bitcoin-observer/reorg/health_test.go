package reorg

import (
	"context"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

func TestLegacyHealthStaysObsoleteAcrossForkTransaction(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[fail], func(t *testing.T) {
			f := setup(t)
			item, e := outbox.HealthItem(outbox.HealthWork{Chain: "naxa-test", Observer: "observer", Genesis: *chaincfg.RegressionNetParams.GenesisHash, Height: 2, Hash: f.old.BlockHash(), MinimumReceivedHeight: 1})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = f.db.Update(revision(t, f.db), func(tx *store.Tx) error { _, e := outbox.Stage(tx, "observer", []outbox.Item{item}); return e }); e != nil {
				t.Fatal(e)
			}
			if tr := drain(t, f.db); len(tr.items) != 0 {
				t.Fatal("unexpected health submissions", len(tr.items))
			}
			c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4}
			if fail {
				c.beforeCommit = func(*store.Tx) error { return errors.New("late failure after health invalidation") }
			}
			_, e = c.Recover(context.Background(), f.page.Tip)
			if (e != nil) != fail {
				t.Fatal(e)
			}
			if e = f.db.View(func(v store.View) error {
				invalid, e := outbox.CheckWorkFrom(v, "observer", item)
				if e != nil {
					return e
				}
				if !invalid {
					t.Fatal("legacy health revived", invalid, fail)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			// Reopen audits the immutable obsolete payload; no fake receipt was
			// created, and neither successful nor failed recovery revives it.
			if _, e = outbox.New(f.db, "observer"); e != nil {
				t.Fatal(e)
			}
		})
	}
}
