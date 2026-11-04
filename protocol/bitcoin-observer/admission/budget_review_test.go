package admission

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
)

// Review probes report observations, not a newly approved memory budget.
func reviewSource(t *testing.T, shape string) (*memorySource, []core.Need) {
	t.Helper()
	if shape == "large-witness" {
		return makeMemorySource(t, 39, 99000)
	}
	if shape == "dense-transactions" {
		return makeMemorySource(t, 16000, 0)
	}
	if shape == "max-dense-transactions" {
		return makeMemorySource(t, 65000, 0)
	}
	s, _ := makeMemorySource(t, 17, 0)
	var b wire.MsgBlock
	if e := b.Deserialize(bytes.NewReader(s.raw)); e != nil {
		t.Fatal(e)
	}
	switch shape {
	case "many-witness-items":
		w := make(wire.TxWitness, 100000)
		for i := range w {
			w[i] = []byte{1}
		}
		b.Transactions[0].TxIn[0].Witness = w
	case "max-witness-items":
		b.Transactions[0].TxIn[0].Witness = make(wire.TxWitness, 3900000)
	case "many-outputs":
		b.Transactions[0].TxOut = nil
		for i := 0; i < 60000; i++ {
			b.Transactions[0].AddTxOut(wire.NewTxOut(1, []byte{0x51}))
		}
	default:
		t.Fatal("unknown shape")
	}
	leaves := make([]chainhash.Hash, len(b.Transactions))
	for i, tx := range b.Transactions {
		leaves[i] = tx.TxHash()
	}
	for len(leaves) > 1 {
		next := make([]chainhash.Hash, 0, (len(leaves)+1)/2)
		for i := 0; i < len(leaves); i += 2 {
			right := leaves[i]
			if i+1 < len(leaves) {
				right = leaves[i+1]
			}
			next = append(next, blockchain.HashMerkleBranches(&leaves[i], &right))
		}
		leaves = next
	}
	b.Header.MerkleRoot = leaves[0]
	var raw bytes.Buffer
	if e := b.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	s.raw = raw.Bytes()
	if len(s.raw) > 4000000 {
		t.Fatal("oversized fixture")
	}
	s.headers = make(map[chainhash.Hash]wire.BlockHeader)
	var needs []core.Need
	for i := 0; i < 8; i++ {
		h := b.Header
		h.Nonce = uint32(i + 1)
		id := h.BlockHash()
		s.headers[id] = h
		s.view.TipHash = core.Hash(id)
		for j := 1; j <= 16; j++ {
			tx := b.Transactions[j]
			var body bytes.Buffer
			if e := tx.SerializeNoWitness(&body); e != nil {
				t.Fatal(e)
			}
			needs = append(needs, core.Need{Ref: core.Ref{Genesis: s.view.Genesis, Block: core.Hash(id), TxID: core.Hash(tx.TxHash()), Index: uint32(j)}, Digest: sha256.Sum256(body.Bytes()), Size: uint32(body.Len())})
		}
	}
	return s, needs
}

func truncatedWitness(t *testing.T) []byte {
	t.Helper()
	s, _ := makeMemorySource(t, 17, 0)
	var raw bytes.Buffer
	// One transaction, one input and one output, followed by a missing witness.
	raw.Write(s.raw[:80])
	raw.WriteByte(1)
	_ = binary.Write(&raw, binary.LittleEndian, uint32(2))
	raw.Write([]byte{0, 1, 1})
	raw.Write(make([]byte, 32))
	_ = binary.Write(&raw, binary.LittleEndian, uint32(0))
	raw.WriteByte(0)
	_ = binary.Write(&raw, binary.LittleEndian, uint32(0xffffffff))
	raw.WriteByte(1)
	_ = binary.Write(&raw, binary.LittleEndian, uint64(1))
	raw.Write([]byte{1, 0x51})
	if e := wire.WriteVarInt(&raw, 0, 4000000); e != nil {
		t.Fatal(e)
	}
	return raw.Bytes()
}

type reviewMeter struct {
	base       runtime.MemStats
	peak       atomic.Uint64
	stop, done chan struct{}
}

func startReviewMeter() *reviewMeter {
	runtime.GC()
	m := &reviewMeter{stop: make(chan struct{}), done: make(chan struct{})}
	runtime.ReadMemStats(&m.base)
	go func() {
		defer close(m.done)
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-m.stop:
				return
			case <-tick.C:
				m.sample()
			}
		}
	}()
	return m
}
func (m *reviewMeter) sample() {
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	if s.HeapAlloc > m.base.HeapAlloc {
		v := s.HeapAlloc - m.base.HeapAlloc
		for old := m.peak.Load(); v > old; old = m.peak.Load() {
			if m.peak.CompareAndSwap(old, v) {
				break
			}
		}
	}
}
func (m *reviewMeter) finish(t *testing.T) {
	t.Helper()
	m.sample()
	close(m.stop)
	<-m.done
	var a runtime.MemStats
	runtime.ReadMemStats(&a)
	runtime.GC()
	var r runtime.MemStats
	runtime.ReadMemStats(&r)
	t.Logf("peak_delta=%d total_alloc=%d retained_delta=%d", m.peak.Load(), a.TotalAlloc-m.base.TotalAlloc, int64(r.HeapAlloc)-int64(m.base.HeapAlloc))
	if m.peak.Load() > 256<<20 {
		t.Fatal("diagnostic safety threshold exceeded; stop campaign")
	}
	if m.peak.Load() > managedMemoryBudget {
		t.Fatalf("64 MiB admission workspace budget exceeded: %d", m.peak.Load())
	}
}
func seedReviewCache(c *Coordinator, s *memorySource) {
	_, life := c.Load()
	if c.cacheGeneration != life.Generation {
		c.cache = nil
	}
	c.cacheGeneration = life.Generation
	for i := 0; len(c.cache) < 4096; i++ {
		n := core.Need{Ref: core.Ref{Genesis: s.view.Genesis, Block: s.view.TipHash, TxID: core.Hash{byte(i), byte(i >> 8), 99}}, Size: 10}
		c.cache = append(c.cache, core.Binding{Need: n, TxCount: 1})
	}
}

func TestBudgetReviewShape(t *testing.T) {
	if os.Getenv("NAXA_D13_BUDGET_REVIEW") != "1" {
		t.Skip("explicit budget review required")
	}
	shape := os.Getenv("NAXA_D13_REVIEW_SHAPE")
	t.Logf("shape=%s Ref=%d Need=%d Binding=%d", shape, unsafe.Sizeof(core.Ref{}), unsafe.Sizeof(core.Need{}), unsafe.Sizeof(core.Binding{}))
	if shape == "truncated-witness-count" {
		raw := truncatedWitness(t)
		var header wire.BlockHeader
		if e := header.Deserialize(bytes.NewReader(raw[:80])); e != nil {
			t.Fatal(e)
		}
		m := startReviewMeter()
		bindings, e := core.BindCompleteBlock(raw, core.Hash(header.BlockHash()), nil)
		m.finish(t)
		runtime.KeepAlive(raw)
		t.Logf("wire=%d rejected=%t bindings=%d error=%v", len(raw), e != nil, len(bindings), e)
		if e == nil || len(bindings) != 0 {
			t.Fatal("truncation granted binding")
		}
		return
	}
	s, needs := reviewSource(t, shape)
	m := startReviewMeter()
	s.peak = &m.peak
	c := New(true)
	c.Start()
	defer c.Close()
	if e := c.Warm(s.view, nil); e != nil {
		t.Fatal(e)
	}
	seedReviewCache(c, s)
	if e := c.Refresh(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	old, oldLife := c.Load()
	oldAt := time.Now()
	first := c.cache[0].Need
	if e := c.Warm(s.view, needs); e != nil {
		t.Fatal(e)
	}
	if e := c.Refresh(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	now, life := c.Load()
	if core.Check(now, life, s.view, needs, time.Now(), core.DefaultPolicy()) != core.Ready {
		t.Fatal("snapshot not ready")
	}
	if core.Check(old, oldLife, s.view, []core.Need{first}, oldAt, core.DefaultPolicy()) != core.Ready {
		t.Fatal("old reader changed")
	}
	if len(c.cache) != 4096 || len(c.demands) != 0 || s.maximum.Load() != 1 {
		t.Fatal("capacity or concurrency changed")
	}
	t.Logf("wire=%d cache=%d max_inflight=%d", len(s.raw), len(c.cache), s.maximum.Load())
	m.finish(t)
	runtime.KeepAlive(old)
	runtime.KeepAlive(now)
	runtime.KeepAlive(c)
	runtime.KeepAlive(s)
}

type reviewPoint struct {
	heap           uint64
	goroutines, fd int
}

func reviewPointNow(t *testing.T) reviewPoint {
	t.Helper()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	files, e := os.ReadDir("/proc/self/fd")
	if e != nil {
		t.Fatal(e)
	}
	return reviewPoint{m.HeapAlloc, runtime.NumGoroutine(), len(files)}
}

func TestBudgetReviewStability(t *testing.T) {
	if os.Getenv("NAXA_D13_BUDGET_REVIEW") != "1" {
		t.Skip("explicit budget review required")
	}
	shape := os.Getenv("NAXA_D13_REVIEW_SHAPE")
	s, needs := reviewSource(t, shape)
	baseline := reviewPointNow(t)
	meter := startReviewMeter()
	s.peak = &meter.peak
	c := New(true)
	c.Start()
	var points []reviewPoint
	for i := 0; i < 35; i++ {
		if i%5 == 0 {
			s.view.ViewID[0] = byte(i + 1)
		}
		if e := c.Warm(s.view, needs); e != nil {
			t.Fatal(e)
		}
		seedReviewCache(c, s)
		if i%5 == 0 {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if e := c.Refresh(ctx, s); e == nil {
				t.Fatal("canceled refresh succeeded")
			}
			snap, life := c.Load()
			if core.Check(snap, life, s.view, needs, time.Now(), core.DefaultPolicy()) == core.Ready {
				t.Fatal("cancellation left Ready")
			}
		}
		if e := c.Refresh(context.Background(), s); e != nil {
			t.Fatal(e)
		}
		snap, life := c.Load()
		if core.Check(snap, life, s.view, needs, time.Now(), core.DefaultPolicy()) != core.Ready {
			t.Fatal("recovery not Ready")
		}
		// Cancellation invalidates cache generation; refill and republish a full cache.
		seedReviewCache(c, s)
		if e := c.Refresh(context.Background(), s); e != nil {
			t.Fatal(e)
		}
		snap, life = c.Load()
		if core.Check(snap, life, s.view, needs, time.Now(), core.DefaultPolicy()) != core.Ready {
			t.Fatal("full-cache recovery not Ready")
		}
		if len(c.cache) != 4096 || len(c.demands) != 0 || s.maximum.Load() != 1 {
			t.Fatal("capacity changed")
		}
		p := reviewPointNow(t)
		if i >= 5 {
			points = append(points, p)
		}
		t.Logf("round=%d warmup=%t heap=%d goroutines=%d fd=%d", i, i < 5, p.heap, p.goroutines, p.fd)
		if meter.peak.Load() > 256<<20 {
			t.Fatal("diagnostic safety threshold exceeded")
		}
	}
	var first, last uint64
	var fg, lg int
	for i := 0; i < 5; i++ {
		first += points[i].heap
		last += points[len(points)-5+i].heap
		fg += points[i].goroutines
		lg += points[len(points)-5+i].goroutines
	}
	growth := (int64(last) - int64(first)) / 5
	for _, p := range points {
		if p.fd != points[0].fd {
			t.Fatal("FD count changed")
		}
	}
	t.Logf("shape=%s retained_mean_growth=%d goroutine_mean_growth=%f", shape, growth, float64(lg-fg)/5)
	if growth > 2<<20 || lg-fg > 10 {
		t.Error("stability diagnostic tolerance exceeded")
	}
	c.Close()
	c = nil
	meter.finish(t)
	after := reviewPointNow(t)
	t.Logf("post_close_heap_delta=%d goroutine_delta=%d fd_delta=%d", int64(after.heap)-int64(baseline.heap), after.goroutines-baseline.goroutines, after.fd-baseline.fd)
	if after.goroutines > baseline.goroutines+2 || after.fd != baseline.fd {
		t.Error("close left resources")
	}
	runtime.KeepAlive(s)
}
