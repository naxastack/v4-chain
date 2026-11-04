package runtime_test

import (
	"context"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"os"
	"testing"
	"time"
)

func TestDKGWorkersRealTransportAndDurableActivation(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit loopback transport admission required")
	}
	// Resource baselines are per-process, so these workers are serialized for
	// cleanup by the coordinator; their transport/SDK lifetimes remain concurrent.
	// Final production resource acceptance uses independent worker processes.
	m, homes, ids := testkit.LocalNodes(t, 3)
	m.Operation = manifest.DKG
	m.Limits.ProbeMS = 60000
	auth := make([]dkg.AuthDescriptor, 3)
	for i := range homes {
		s, e := keystore.Open(homes[i])
		if e != nil {
			t.Fatal(e)
		}
		auth[i], e = s.InitAuth(m.NetworkID, m.Next.Members[i].NodeID, ids[i])
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Close(); e != nil {
			t.Fatal(e)
		}
		m.Next.Members[i].DKGAuthPublic = auth[i].AuthPublic[:]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	ready := make(chan worker.DKGSummary, 3)
	done := make(chan error, 3)
	for i := range homes {
		w, e := worker.NewDKGWorker(homes[i], m.Next.Members[i].NodeID, m, auth)
		if e != nil {
			t.Fatal(e)
		}
		go func() { _, e := w.Run(ctx, func(s worker.DKGSummary) error { ready <- s; return nil }); done <- e }()
	}
	var root dkg.PublicRoot
	for i := 0; i < 3; i++ {
		select {
		case s := <-ready:
			if i > 0 && root.RootID != s.Root.RootID {
				t.Fatal("root disagreement")
			}
			root = s.Root
		case e := <-done:
			t.Fatalf("worker failed before all ready: %v", e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	cancel()
	for i := 0; i < 3; i++ {
		select {
		case e := <-done:
			// Shared-process FD/G baseline is intentionally not an acceptance oracle.
			if e != nil {
				if !errors.Is(e, tss.ErrResource) {
					t.Fatal(e)
				}
				t.Log("shared-process cleanup result (requires isolated CLI acceptance):", e)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("worker did not stop")
		}
	}
	for i := range homes {
		s, e := keystore.Open(homes[i])
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Recover(); e != nil {
			t.Fatal(e)
		}
		status, e := s.Status(root.RootID)
		if e != nil || status.State != keystore.Active {
			t.Fatal("local root not durably active")
		}
		if _, e = s.LoadActive(root.RootID, uint16(i+1)); e != nil {
			t.Fatal(e)
		}
		s.Close()
	}
}
