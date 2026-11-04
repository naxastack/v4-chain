package admission

import (
	"bytes"
	"context"
	"crypto/sha256"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	"testing"
	"time"
)

type genesisSource struct {
	fail   bool
	blocks int
}

func (s *genesisSource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{Genesis: *chaincfg.RegressionNetParams.GenesisHash, Ready: !s.fail}, nil
}
func (s *genesisSource) Hash(context.Context, int64) (chainhash.Hash, error) {
	return *chaincfg.RegressionNetParams.GenesisHash, nil
}
func (s *genesisSource) Block(ctx context.Context, _ chainhash.Hash) ([]byte, error) {
	s.blocks++
	var b bytes.Buffer
	err := chaincfg.RegressionNetParams.GenesisBlock.Serialize(&b)
	return b.Bytes(), err
}
func TestCoordinatorActualBlockCacheFaultAndRecovery(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisBlock
	id := g.Transactions[0].TxHash()
	var tx bytes.Buffer
	g.Transactions[0].SerializeNoWitness(&tx)
	view := core.AcceptedView{ChainID: "naxa-test", Genesis: core.Hash(g.BlockHash()), TipHash: core.Hash(g.BlockHash())}
	need := core.Need{Ref: core.Ref{Genesis: view.Genesis, Block: view.TipHash, TxID: core.Hash(id)}, Digest: sha256.Sum256(tx.Bytes()), Size: uint32(tx.Len())}
	c := New(true)
	c.Start()
	if err := c.Warm(view, []core.Need{need}); err != nil {
		t.Fatal(err)
	}
	src := &genesisSource{}
	if err := c.Refresh(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	snap, life := c.Load()
	if core.Check(snap, life, view, []core.Need{need}, time.Now(), core.DefaultPolicy()) != core.Ready {
		t.Fatal("no actual binding")
	}
	if err := c.Refresh(context.Background(), src); err != nil || src.blocks != 1 {
		t.Fatal("cached binding refetched", err, src.blocks)
	}
	src.fail = true
	if c.Refresh(context.Background(), src) == nil {
		t.Fatal("fault accepted")
	}
	src.fail = false
	if err := c.Refresh(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	snap, life = c.Load()
	if core.Check(snap, life, view, []core.Need{need}, time.Now(), core.DefaultPolicy()) != core.DataMissing {
		t.Fatal("old generation binding reused")
	}
	if err := c.Warm(view, []core.Need{need}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Refresh(ctx, src); err == nil {
		t.Fatal("cancelled build published")
	}
}

func TestCoordinatorBoundedLRUEviction(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisBlock
	var raw bytes.Buffer
	g.Transactions[0].SerializeNoWitness(&raw)
	view := core.AcceptedView{ChainID: "test", Genesis: core.Hash(g.BlockHash()), TipHash: core.Hash(g.BlockHash())}
	c := New(true)
	c.Start()
	if err := c.Warm(view, nil); err != nil {
		t.Fatal(err)
	}
	_, life := c.Load()
	c.cacheGeneration = life.Generation
	// Seed private cache entries to isolate the 4096/4097 LRU boundary from IO.
	for i := 0; i < 4096; i++ {
		n := core.Need{Ref: core.Ref{Genesis: view.Genesis, Block: view.TipHash, TxID: core.Hash{byte(i), byte(i >> 8)}}, Size: 10}
		c.cache = append(c.cache, core.Binding{Need: n, TxCount: 1})
	}
	first := c.cache[0].Need
	need := core.Need{Ref: core.Ref{Genesis: view.Genesis, Block: view.TipHash, TxID: core.Hash(g.Transactions[0].TxHash())}, Digest: sha256.Sum256(raw.Bytes()), Size: uint32(raw.Len())}
	if err := c.Warm(view, []core.Need{need}); err != nil {
		t.Fatal(err)
	}
	if err := c.Refresh(context.Background(), &genesisSource{}); err != nil {
		t.Fatal(err)
	}
	snap, life := c.Load()
	if len(c.cache) != 4096 || core.Check(snap, life, view, []core.Need{first}, time.Now(), core.DefaultPolicy()) != core.DataMissing || core.Check(snap, life, view, []core.Need{need}, time.Now(), core.DefaultPolicy()) != core.Ready {
		t.Fatal("cache did not evict oldest binding")
	}
}

func TestBadPositionDemandDoesNotPoisonValidDemand(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisBlock
	var raw bytes.Buffer
	g.Transactions[0].SerializeNoWitness(&raw)
	view := core.AcceptedView{ChainID: "test", Genesis: core.Hash(g.BlockHash()), TipHash: core.Hash(g.BlockHash())}
	valid := core.Need{Ref: core.Ref{Genesis: view.Genesis, Block: view.TipHash, TxID: core.Hash(g.Transactions[0].TxHash())}, Digest: sha256.Sum256(raw.Bytes()), Size: uint32(raw.Len())}
	bad := valid
	bad.Ref.Index = 1
	c := New(true)
	c.Start()
	if err := c.Warm(view, []core.Need{bad, valid}); err != nil {
		t.Fatal(err)
	}
	if err := c.Refresh(context.Background(), &genesisSource{}); err != nil {
		t.Fatal(err)
	}
	snap, life := c.Load()
	if core.Check(snap, life, view, []core.Need{valid}, time.Now(), core.DefaultPolicy()) != core.Ready || core.Check(snap, life, view, []core.Need{bad}, time.Now(), core.DefaultPolicy()) != core.DataMissing || len(c.demands) != 0 {
		t.Fatal("invalid demand poisoned queue")
	}
}
