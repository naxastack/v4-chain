package noderuntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

type fifoDeriver struct{}

func (fifoDeriver) Derive(root core.AddressRoot, path []uint32) ([]byte, error) {
	hash := sha256.Sum256(binary.BigEndian.AppendUint32(bytes.Clone(root.Point), path[1]))
	return append([]byte{0x51, 32}, hash[:]...), nil
}

type publicRegistrySource struct {
	db  *leveldb.Store
	ref rw.RegistrySnapshotRefV2
}

func (s *publicRegistrySource) ManifestV2(context.Context) (rw.RegistrySnapshotRefV2, error) {
	return s.ref, nil
}
func (s *publicRegistrySource) RevisionsV2(ctx context.Context, ref rw.RegistrySnapshotRefV2, after uint64, limit uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error) {
	page, e := core.PagePublicRevisions(s.db, ref.State.Core(), after, limit)
	if e != nil {
		return nil, 0, false, e
	}
	events := make([]rw.PublicRegistryRevisionV2, len(page.Events))
	for i, v := range page.Events {
		events[i] = rw.RevisionFromCore(v)
	}
	next := after + uint64(len(events))
	return events, next, next == ref.State.Revision, nil
}

type fifoBlockSource struct {
	hashes []chainhash.Hash
	blocks map[chainhash.Hash][]byte
}

func (s *fifoBlockSource) Hash(ctx context.Context, h int64) (chainhash.Hash, error) {
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	if h < 0 || h >= int64(len(s.hashes)) {
		return chainhash.Hash{}, errors.New("missing height")
	}
	return s.hashes[h], nil
}
func (s *fifoBlockSource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	b, ok := s.blocks[h]
	if !ok {
		return nil, errors.New("missing block")
	}
	return bytes.Clone(b), nil
}
func TestV2DriverDenseRegistrationsFinishOldViewsAndKeepFacts(t *testing.T) {
	ctx := context.Background()
	g := chaincfg.RegressionNetParams.GenesisBlock
	source := &fifoBlockSource{blocks: map[chainhash.Hash][]byte{}}
	var raw bytes.Buffer
	g.Serialize(&raw)
	source.hashes = append(source.hashes, g.BlockHash())
	source.blocks[g.BlockHash()] = bytes.Clone(raw.Bytes())
	for i := uint32(1); i <= 4; i++ {
		tx := g.Transactions[0].Copy()
		tx.LockTime = i
		block := wire.MsgBlock{Header: g.Header, Transactions: []*wire.MsgTx{tx}}
		block.Header.PrevBlock = source.hashes[len(source.hashes)-1]
		block.Header.MerkleRoot = tx.TxHash()
		block.Header.Nonce = i
		raw.Reset()
		block.Serialize(&raw)
		hash := block.BlockHash()
		source.hashes = append(source.hashes, hash)
		source.blocks[hash] = bytes.Clone(raw.Bytes())
	}
	chain, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer chain.Close()
	ref := emptyRuntimeRef(t)
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := core.AddressRoot{WalletID: ref.State.WalletId, RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
	policy := core.AddressPolicy{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: ref.State.BitcoinGenesis, Root: root, GenerationRule: 1, Enabled: true}
	if e = core.ConfigureAddressPolicy(chain, policy, 0); e != nil {
		t.Fatal(e)
	}
	tip := registry.Point{Height: 4, Hash: source.hashes[4][:]}
	public := &publicRegistrySource{db: chain}
	capture := func() {
		m, e := core.CaptureManifestV2(chain)
		if e != nil {
			t.Fatal(e)
		}
		ref.State = rw.StateFromCore(m, root.WalletID, 1)
		ref.NaxaHeight = m.Revision + 10
		ref.AcceptedTip = rw.RegistryHeaderV2{Height: tip.Height, Hash: tip.Hash}
		ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
		public.ref = ref
	}
	capture()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 2000, MaxBytes: 8 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}})
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	driver, e := newDriver(db, source, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	defer driver.closeRegistry()
	if e = driver.setRegistryV2(public, func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	var first registry.PendingView
	for i, owner := range []string{"alice", "bob", "carol"} {
		at := core.Block{Height: uint64(i + 1), Hash: bytes.Repeat([]byte{9}, 32)}
		b, e := core.RequestDerived(chain, "naxa-test", []byte(owner), at, root, fifoDeriver{})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = core.FinalizeDerived(chain, "naxa-test", []byte(owner), b.RequestID, at, root, fifoDeriver{}, &core.Point{Hash: ref.ScanAnchor.Hash}, 1, true); e != nil {
			t.Fatal(e)
		}
		capture()
		if _, e = driver.stepV2(ctx, ref, tip); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			views, e := driver.v2.PendingViews(ctx)
			if e != nil || len(views) != 1 {
				t.Fatal(views, e)
			}
			first = views[0]
		}
	}
	for i := 0; i < 80; i++ {
		result, e := driver.stepV2(ctx, ref, tip)
		if e != nil {
			t.Fatal(i, e)
		}
		views, e := driver.v2.PendingViews(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if len(views) == 0 && result.Assembled {
			break
		}
		if i == 79 {
			t.Fatal("old views starved", views, result)
		}
	}
	if _, e = backfill.ReadFact(db, registry.PageFromV2(first.Ref), 4); e != nil {
		t.Fatal("old view facts lost before completion", e)
	}
	views, e := driver.v2.PendingViews(ctx)
	if e != nil || len(views) != 0 {
		t.Fatal(views, e)
	}
}
