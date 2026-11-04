package runtime_test

import (
	"context"
	"errors"
	"go.uber.org/goleak"
	"os"
	"testing"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
)

func TestWorkerRejectsUnavailableOperationsAndWrongIdentity(t *testing.T) {
	m, homes, _ := testkit.LocalNodes(t, 3)
	if _, e := worker.NewWorker(homes[0], m.Next.Members[1].NodeID, m); !errors.Is(e, tss.ErrAuth) {
		t.Fatalf("identity mismatch: %v", e)
	}
	m.Operation = manifest.DKG
	if _, e := worker.NewWorker(homes[0], m.Next.Members[0].NodeID, m); !errors.Is(e, tss.ErrOperationNotImplemented) {
		t.Fatalf("fake DKG: %v", e)
	}
}
func TestWorkerCloseJoinsOwnedTasks(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_INTEGRATION") != "1" {
		t.Skip("explicit loopback integration required")
	}
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	m, homes, _ := testkit.LocalNodes(t, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ready := make(chan worker.PublicSummary, 3)
	results := make(chan struct {
		s worker.PublicSummary
		e error
	}, 3)
	stops := make([]context.CancelFunc, 3)
	for i := range homes {
		w, e := worker.NewWorker(homes[i], m.Next.Members[i].NodeID, m)
		if e != nil {
			t.Fatal(e)
		}
		local, stop := context.WithCancel(ctx)
		stops[i] = stop
		go func() {
			s, e := w.Run(local, func(s worker.PublicSummary) error { ready <- s; return nil })
			results <- struct {
				s worker.PublicSummary
				e error
			}{s, e}
		}()
	}
	for i := 0; i < 3; i++ {
		select {
		case <-ready:
		case result := <-results:
			t.Fatalf("premature worker exit: %v", result.e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	for _, stop := range stops {
		stop()
	}
	for i := 0; i < 3; i++ {
		select {
		case result := <-results:
			if result.e != nil || result.s.Status != "completed" || result.s.Broadcasts != 1 || result.s.AfterFD > result.s.BeforeFD {
				t.Fatalf("worker final: %+v %v", result.s, result.e)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
func TestWorkerCanceledBeforeStart(t *testing.T) {
	m, homes, _ := testkit.LocalNodes(t, 3)
	w, e := worker.NewWorker(homes[0], m.Next.Members[0].NodeID, m)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := w.Run(ctx, nil); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancel: %v", e)
	}
}
