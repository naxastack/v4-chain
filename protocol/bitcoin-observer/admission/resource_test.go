package admission

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
)

// Development acceptance budget for the isolated admission workspace, not RSS
// or Neutrino's decoded blocks. Reviewed against cold/natural-GC probes.
const managedMemoryBudget = 64 << 20

// Synthetic, structurally complete wire pressure only; not Bitcoin consensus
// validity, network readiness, or a substitute for the real P2P/voting tests.
type memorySource struct {
	raw             []byte
	headers         map[chainhash.Hash]wire.BlockHeader
	view            core.AcceptedView
	active, maximum atomic.Int32
	peak            *atomic.Uint64
}

func (s *memorySource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{Genesis: chainhash.Hash(s.view.Genesis), Ready: true}, nil
}
func (s *memorySource) Hash(context.Context, int64) (chainhash.Hash, error) {
	return chainhash.Hash(s.view.TipHash), nil
}
func (s *memorySource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.peak.Load() > 256<<20 {
		return nil, fmt.Errorf("diagnostic safety threshold exceeded")
	}
	active := s.active.Add(1)
	defer s.active.Add(-1)
	if active > s.maximum.Load() {
		s.maximum.Store(active)
	}
	header, ok := s.headers[h]
	if !ok {
		return nil, fmt.Errorf("unknown fixture block")
	}
	raw := bytes.Clone(s.raw)
	var head bytes.Buffer
	if err := header.Serialize(&head); err != nil {
		return nil, err
	}
	copy(raw, head.Bytes())
	return raw, nil
}

func makeMemorySource(t *testing.T, count, witnessBytes int) (*memorySource, []core.Need) {
	t.Helper()
	header := chaincfg.RegressionNetParams.GenesisBlock.Header
	block := wire.NewMsgBlock(&header)
	for i := 0; i < count; i++ {
		tx := wire.NewMsgTx(2)
		in := wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{1}, Index: uint32(i)}, nil, nil)
		if witnessBytes > 0 {
			in.Witness = wire.TxWitness{bytes.Repeat([]byte{3}, witnessBytes)}
		}
		tx.AddTxIn(in)
		tx.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
		block.AddTransaction(tx)
	}
	var leaves []chainhash.Hash
	for _, tx := range block.Transactions {
		leaves = append(leaves, tx.TxHash())
	}
	for len(leaves) > 1 {
		var next []chainhash.Hash
		for i := 0; i < len(leaves); i += 2 {
			right := leaves[i]
			if i+1 < len(leaves) {
				right = leaves[i+1]
			}
			next = append(next, blockchain.HashMerkleBranches(&leaves[i], &right))
		}
		leaves = next
	}
	block.Header.MerkleRoot = leaves[0]
	var raw bytes.Buffer
	if err := block.Serialize(&raw); err != nil {
		t.Fatal(err)
	}
	if raw.Len() > 4_000_000 {
		t.Fatal("fixture exceeds wire budget")
	}
	s := &memorySource{raw: raw.Bytes(), headers: map[chainhash.Hash]wire.BlockHeader{}}
	gen := chaincfg.RegressionNetParams.GenesisHash
	s.view = core.AcceptedView{ChainID: "naxa-resource", Genesis: core.Hash(*gen), Rule: 1, TipHeight: 8, ViewID: core.Hash{7}}
	var needs []core.Need
	for i := 0; i < 8; i++ {
		h := block.Header
		h.Nonce = uint32(i + 1)
		hash := h.BlockHash()
		s.headers[hash] = h
		s.view.TipHash = core.Hash(hash)
		for j := 0; j < 16; j++ {
			var body bytes.Buffer
			tx := block.Transactions[j]
			if err := tx.SerializeNoWitness(&body); err != nil {
				t.Fatal(err)
			}
			needs = append(needs, core.Need{Ref: core.Ref{Genesis: s.view.Genesis, Block: core.Hash(hash), TxID: core.Hash(tx.TxHash()), Index: uint32(j)}, Digest: sha256.Sum256(body.Bytes()), Size: uint32(body.Len())})
		}
	}
	return s, needs
}

func TestAdmissionManagedMemoryPressure(t *testing.T) {
	if os.Getenv("NAXA_D13_RESOURCE") != "1" {
		t.Skip("explicit managed-memory pressure probe required")
	}
	for _, scenario := range []struct {
		name           string
		count, witness int
	}{{"large-witness", 39, 99000}, {"dense-transactions", 16000, 0}} {
		t.Run(scenario.name, func(t *testing.T) {
			src, needs := makeMemorySource(t, scenario.count, scenario.witness)
			runtime.GC()
			var before runtime.MemStats
			runtime.ReadMemStats(&before)
			var peak atomic.Uint64
			src.peak = &peak
			sample := func() {
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				if m.HeapAlloc > before.HeapAlloc {
					delta := m.HeapAlloc - before.HeapAlloc
					for old := peak.Load(); delta > old; old = peak.Load() {
						if peak.CompareAndSwap(old, delta) {
							break
						}
					}
				}
			}
			stop, done := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				ticker := time.NewTicker(time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-stop:
						return
					case <-ticker.C:
						sample()
					}
				}
			}()
			defer func() { close(stop); <-done }()
			c := New(true)
			c.Start()
			defer c.Close()
			if err := c.Warm(src.view, nil); err != nil {
				t.Fatal(err)
			}
			_, life := c.Load()
			c.cacheGeneration = life.Generation
			for i := 0; i < 4096; i++ {
				need := core.Need{Ref: core.Ref{Genesis: src.view.Genesis, Block: src.view.TipHash, TxID: core.Hash{byte(i), byte(i >> 8), 99}}, Size: 10}
				c.cache = append(c.cache, core.Binding{Need: need, TxCount: 1})
			}
			first := c.cache[0].Need
			if err := c.Refresh(context.Background(), src); err != nil {
				t.Fatal(err)
			}
			old, oldLife := c.Load()
			oldTime := time.Now()
			if err := c.Warm(src.view, needs); err != nil {
				t.Fatal(err)
			}
			if len(c.demands) != 128 {
				t.Fatal("queue is not full")
			}
			started := time.Now()
			err := c.Refresh(context.Background(), src)
			sample()
			var after runtime.MemStats
			runtime.ReadMemStats(&after)
			runtime.GC()
			var retained runtime.MemStats
			runtime.ReadMemStats(&retained)
			retainedDelta := int64(retained.HeapAlloc) - int64(before.HeapAlloc)
			t.Logf("wire=%d tx_count=%d queue=128 cache=%d peak_heap_delta=%d retained_delta=%d total_alloc_delta=%d refresh=%s max_inflight=%d", len(src.raw), scenario.count, len(c.cache), peak.Load(), retainedDelta, after.TotalAlloc-before.TotalAlloc, time.Since(started), src.maximum.Load())
			if err != nil {
				t.Fatal(err)
			}
			current, currentLife := c.Load()
			if core.Check(current, currentLife, src.view, needs, time.Now(), core.DefaultPolicy()) != core.Ready {
				t.Fatal("new snapshot not ready")
			}
			if core.Check(old, oldLife, src.view, []core.Need{first}, oldTime, core.DefaultPolicy()) != core.Ready {
				t.Fatal("retained reader mutated")
			}
			if len(c.cache) != 4096 || len(c.demands) != 0 || src.maximum.Load() != 1 {
				t.Fatal("cache/queue/inflight bound failed")
			}
			runtime.KeepAlive(old)
			runtime.KeepAlive(current)
			runtime.KeepAlive(c)
			runtime.KeepAlive(src)
			if peak.Load() > managedMemoryBudget {
				t.Errorf("64 MiB admission managed-memory budget exceeded: %d", peak.Load())
			}
		})
	}
}
