package registry

import (
	"context"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"path/filepath"
	"testing"
)

func TestLegacyBaseDoesNotAdmitAnEmptyInventedV2Projection(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	page := durablePage()
	if _, e = InstallSnapshot(db, 0, "naxa-test", page); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(1, func(tx *store.Tx) error { return StageLegacyBase(tx, "naxa-test", [32]byte{1}, [32]byte{2}, 1) }); e != nil {
		t.Fatal(e)
	}
	ref := emptyWireRef(t)
	ref.State.NaxaChainId = "naxa-test"
	m, e := core.InitialPublicManifest(ref.State.Core(), ref.State.WalletId, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref.State = rw.StateFromCore(m, ref.State.WalletId, 1)
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	index, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	id, e := index.BeginInstall(context.Background(), ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = index.Activate(context.Background(), id); e == nil {
		t.Fatal("old ownership silently overwritten by empty v2 state")
	}
	db.View(func(v store.View) error {
		base, e := LegacyBaseFrom(v, "naxa-test")
		if e != nil || base == nil || base.Verified || base.WorkComplete {
			t.Fatal(base, e)
		}
		return nil
	})
}
