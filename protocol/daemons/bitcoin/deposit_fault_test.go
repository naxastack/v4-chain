package bitcoin_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// This is an isolated logical-queue test, not a root-disk or power-loss test.
func TestD15RetainedQueueBudgetIsAtomic(t *testing.T) {
	cfg := store.Config{Domain: [32]byte{15}, Limits: store.Limits{
		MaxRecords: 20000, MaxBytes: 16 << 20, MaxValueBytes: 1 << 16,
		MaxBatchBytes: 16 << 20, MaxBatchOps: 20000,
	}}
	db, err := store.Open(filepath.Join(t.TempDir(), "queue"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items := make([]outbox.Item, outbox.MaxEntries)
	for i := range items {
		items[i] = outbox.Item{Kind: outbox.Header, Identity: binary.BigEndian.AppendUint64(nil, uint64(i)), Payload: []byte("bounded-test-work")}
	}
	rev, err := db.Update(0, func(tx *store.Tx) error { _, err := outbox.Stage(tx, "test-account", items); return err })
	if err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err = db.View(func(v store.View) error { var e error; before, e = v.Get([]byte("outbox/v1/meta")); return e }); err != nil {
		t.Fatal(err)
	}
	_, err = db.Update(rev, func(tx *store.Tx) error {
		if err := tx.Put([]byte("d15/test/partial"), []byte("must-rollback")); err != nil {
			return err
		}
		_, err := outbox.Stage(tx, "test-account", []outbox.Item{{Kind: outbox.Header, Identity: []byte("overflow"), Payload: []byte("no-space")}})
		return err
	})
	if !errors.Is(err, store.ErrBudget) {
		t.Fatal("retained queue limit did not reject overflow", err)
	}
	if err = db.View(func(v store.View) error {
		after, err := v.Get([]byte("outbox/v1/meta"))
		if err != nil {
			return err
		}
		partial, err := v.Get([]byte("d15/test/partial"))
		if err != nil {
			return err
		}
		var bounds struct{ Head, Tail uint64 }
		if err := json.Unmarshal(after, &bounds); err != nil {
			return err
		}
		if v.Revision != rev || !bytes.Equal(before, after) || len(partial) != 0 || bounds.Head != 0 || bounds.Tail != outbox.MaxEntries {
			t.Fatal("queue budget failure leaked partial writes", v.Revision, rev, bounds)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Existing identities remain idempotent even at the retained-entry limit.
	if _, err = db.Update(rev, func(tx *store.Tx) error { _, err := outbox.Stage(tx, "test-account", items[:1]); return err }); err != nil {
		t.Fatal(err)
	}
}
