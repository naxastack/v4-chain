package certification

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"testing"
)

func TestV2EvidenceAssemblyAtomicOutboxAndResumeWithoutLegacyScopes(t *testing.T) {
	legacy := setup(t)
	ctx := context.Background()
	g := chaincfg.RegressionNetParams.GenesisHash
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: legacy.Chain, Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{1}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	index, _ := registry.NewRegistryDB(legacy.DB, func(b []byte) (string, error) { return string(b), nil })
	id, e := index.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = index.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	pin, e := index.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer pin.Close()
	scan := backfill.Worker{DB: legacy.DB, History: legacy.History, Chain: legacy.Chain, RegistryReader: pin}
	if p, e := scan.Step(ctx); e != nil || !p.Done {
		t.Fatal(p, e)
	}
	failure := errors.New("after outbox before watermark")
	worker := V2Worker{DB: legacy.DB, History: legacy.History, Reader: pin, Chain: legacy.Chain, Account: "observer", beforeCommit: func(*store.Tx) error { return failure }}
	if _, e = worker.Step(ctx); !errors.Is(e, failure) {
		t.Fatal(e)
	}
	legacy.DB.View(func(v store.View) error {
		b, e := v.Get([]byte("outbox/v1/entry/0000000000"))
		if e != nil || b != nil {
			t.Fatal("partial queue commit", e)
		}
		return nil
	})
	worker.beforeCommit = nil
	done, e := worker.Step(ctx)
	if e != nil || !done.Done || done.NextHeight != 1 {
		t.Fatal(done, e)
	}
	again, e := worker.Step(ctx)
	if e != nil || again != done {
		t.Fatal("resume repeated work", again, e)
	}
	legacy.DB.View(func(v store.View) error {
		b, e := v.Get(activeKey)
		if e != nil || b != nil {
			t.Fatal("new work acquired old coverage active", e)
		}
		return nil
	})
	var revision uint64
	legacy.DB.View(func(v store.View) error { revision = v.Revision; return nil })
	if _, e = legacy.DB.Update(revision, func(tx *store.Tx) error { return tx.Delete([]byte("outbox/v1/entry/0000000000")) }); e != nil {
		t.Fatal(e)
	}
	if _, e = worker.Step(ctx); e == nil {
		t.Fatal("watermark masked a lost outbox record")
	}

}
