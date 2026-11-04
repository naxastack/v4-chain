package admission

import (
	"context"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	"os"
	"runtime"
	"testing"
	"time"
)

// This work phase uses natural GC, not a per-iteration forced collection.
func TestBudgetReviewNaturalGC(t *testing.T) {
	if os.Getenv("NAXA_D13_BUDGET_REVIEW") != "1" {
		t.Skip("explicit resource review required")
	}
	s, needs := reviewSource(t, os.Getenv("NAXA_D13_REVIEW_SHAPE"))
	c := New(true)
	c.Start()
	defer c.Close()
	dummy := startReviewMeter()
	s.peak = &dummy.peak
	refresh := func(i int) {
		t.Helper()
		if i%10 == 0 {
			s.view.ViewID[0] = byte(i + 1)
		}
		if e := c.Warm(s.view, needs); e != nil {
			t.Fatal(e)
		}
		seedReviewCache(c, s)
		if i%10 == 0 {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if e := c.Refresh(ctx, s); e == nil {
				t.Fatal("cancellation ignored")
			}
		}
		if e := c.Refresh(context.Background(), s); e != nil {
			t.Fatal(e)
		}
		seedReviewCache(c, s)
		if e := c.Refresh(context.Background(), s); e != nil {
			t.Fatal(e)
		}
		snap, life := c.Load()
		if core.Check(snap, life, s.view, needs, time.Now(), core.DefaultPolicy()) != core.Ready || len(c.cache) != 4096 || len(c.demands) != 0 || s.maximum.Load() != 1 {
			t.Fatal("bounded ready state lost")
		}
	}
	for i := 0; i < 5; i++ {
		refresh(i)
	}
	dummy.finish(t)
	baseline := reviewPointNow(t)
	m := startReviewMeter()
	s.peak = &m.peak
	var previous *core.Snapshot
	for i := 0; i < 100; i++ {
		previous, _ = c.Load()
		refresh(i + 5)
		if i%10 == 0 {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			t.Logf("round=%d heap=%d num_gc=%d", i, stats.HeapAlloc, stats.NumGC)
		}
		if m.peak.Load() > 256<<20 {
			t.Fatal("diagnostic safety threshold exceeded")
		}
	}
	m.finish(t)
	after := reviewPointNow(t)
	growth := int64(after.heap) - int64(baseline.heap)
	t.Logf("natural_gc_retained_growth=%d goroutine_growth=%d fd_growth=%d", growth, after.goroutines-baseline.goroutines, after.fd-baseline.fd)
	if growth > 2<<20 || after.goroutines > baseline.goroutines+2 || after.fd != baseline.fd {
		t.Fatal("natural GC stability tolerance exceeded")
	}
	runtime.KeepAlive(previous)
	runtime.KeepAlive(c)
	runtime.KeepAlive(s)
}
