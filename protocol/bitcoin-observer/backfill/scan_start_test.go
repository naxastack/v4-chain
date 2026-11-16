package backfill

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"testing"
)

type scanStartFixtureReader struct {
	registry.RegistryScriptReader
	ref registry.SnapshotRefV2
}

func (r scanStartFixtureReader) Ref() registry.SnapshotRefV2   { return r.ref }
func TestV2ScanStartsAtRegisteredBlockAndResumes(t *testing.T) { exerciseV2ScanStart(t, false) }
func exerciseV2ScanStart(t *testing.T, recoverEarlier bool, unknown ...bool) {
	ctx := context.Background()
	db, h := setup(t, 100)
	g := chaincfg.RegressionNetParams.GenesisBlock
	blocks := []*wire.MsgBlock{g}
	for n := uint32(1); n <= 3; n++ {
		cb := g.Transactions[0].Copy()
		cb.LockTime = n
		b := &wire.MsgBlock{Header: g.Header, Transactions: []*wire.MsgTx{cb}}
		b.Header.PrevBlock = blocks[len(blocks)-1].BlockHash()
		b.Header.MerkleRoot = cb.TxHash()
		b.Header.Nonce = n
		blocks = append(blocks, b)
	}
	for height, b := range blocks {
		var raw bytes.Buffer
		b.Serialize(&raw)
		var rev uint64
		db.View(func(v store.View) error { rev = v.Revision; return nil })
		if _, err := h.Append(rev, uint32(height), b.BlockHash(), raw.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	genesis := g.BlockHash()
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: genesis[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, err := core.InitialPublicManifest(m, wallet, 1)
	if err != nil {
		t.Fatal(err)
	}
	tip := blocks[3].BlockHash()
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{1}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: genesis[:]}, AcceptedTip: rw.RegistryHeaderV2{Height: 3, Hash: tip[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	idx, err := registry.NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	if err != nil {
		t.Fatal(err)
	}
	id, err := idx.BeginInstall(ctx, ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = idx.Activate(ctx, id); err != nil {
		t.Fatal(err)
	}
	pin, err := idx.OpenActive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pin.Close()
	start := blocks[2].BlockHash()
	local := pin.Ref()
	local.WorkStart = &registry.Point{Height: 2, Hash: start[:]}
	reader := scanStartFixtureReader{pin, local}
	w := Worker{DB: db, History: h, Chain: "naxa-test", RegistryReader: reader}
	first, err := w.Step(ctx)
	if err != nil || first.NextHeight != 3 || first.Done {
		t.Fatal(first, err)
	}
	again := Worker{DB: db, History: h, Chain: "naxa-test", RegistryReader: reader}
	last, err := again.Step(ctx)
	if err != nil || last.NextHeight != 4 || !last.Done {
		t.Fatal(last, err)
	}
	if recoverEarlier {
		if len(unknown) > 0 && unknown[0] {
			var revision uint64
			db.View(func(v store.View) error { revision = v.Revision; return nil })
			if _, e := db.Update(revision, func(tx *store.Tx) error { return StageUnknown(tx, registry.PageFromV2(local)) }); e != nil {
				t.Fatal(e)
			}
		}

		hash := blocks[1].BlockHash()
		local.WorkStart = &registry.Point{Height: 1, Hash: hash[:]}
		recovered := Worker{DB: db, History: h, Chain: "naxa-test", RegistryReader: scanStartFixtureReader{pin, local}}
		progress, e := recovered.Step(ctx)
		if len(unknown) > 0 && unknown[0] {
			if !errors.Is(e, safety.ErrRequired) {
				t.Fatal("recovery cleared unknown safety state", progress, e)
			}
			return
		}

		if e != nil || progress.NextHeight != 2 || progress.Done {
			t.Fatal("recovered earlier start did not initialize pending work", progress, e)
		}
		return
	}
	page := registry.PageFromV2(local)
	if _, err = ReadFact(db, page, 0); err == nil {
		t.Fatal("unexpected genesis rescan")
	}
	if _, err = ReadFact(db, page, 2); err != nil {
		t.Fatal("start block not scanned", err)
	}
}

// A recovered common ancestor is earlier than the original scan-start block.
func TestV2RecoveredEarlierStartReinitializesPendingState(t *testing.T) {
	// Reuse the complete non-zero-start fixture with a recovery assertion enabled.
	exerciseV2ScanStart(t, true)
}

func TestV2EarlierStartCannotClearUnknownSafetyState(t *testing.T) {
	exerciseV2ScanStart(t, true, true)
}
