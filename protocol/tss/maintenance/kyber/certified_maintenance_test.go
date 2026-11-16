package kyber

import (
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
	"time"
)

func TestCertifiedReshareMatrix(t *testing.T) {
	for _, tc := range []struct {
		name string
		next []int
		t    int
	}{{"replace", []int{0, 1, 3}, 2}, {"all-new", []int{3, 4, 5}, 2}, {"grow-raise", []int{0, 1, 2, 3}, 3}, {"grow-reindex", []int{0, 2, 1, 3}, 3}, {"same-raise", []int{0, 1, 2}, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			old, cfgs := bridgeFixture(t)
			m, old, auth := driverManifest(t, old, tc.next, tc.t, []int{0, 1, 2})
			base, keys := testkit.Fixture(t, 8)
			bridges := map[uint16]*Bridge{}
			for _, role := range m.Participants {
				var cfg *frost.Config
				if role.OldDealer {
					cfg = cfgs[role.OldSlot-1]
				}
				keySlot := uint16(0)
				for _, v := range base.Next.Members {
					if v.NodeID == role.NodeID {
						keySlot = v.Slot
					}
				}
				seq := uint32(0)
				next := func() uint32 { seq++; return seq }
				b, e := NewBridge(m, old, role.RouteSlot, auth[role.NodeID], cfg, keys[keySlot], certificateLog{}, next)
				if e != nil {
					t.Fatal(e)
				}
				bridges[role.RouteSlot] = b
				t.Cleanup(b.Driver().Stop)
			}
			queue := []wire.Frame{}
			for _, role := range m.SortedParticipants() {
				frames, e := bridges[role.RouteSlot].Start()
				if e != nil {
					t.Fatal(e)
				}
				queue = append(queue, frames...)
			}
			delivered := 0
			certs := 0
			for len(queue) > 0 {
				index := 0
				if delivered%2 == 1 {
					index = len(queue) - 1
				}
				f := queue[index]
				queue = append(queue[:index], queue[index+1:]...)
				delivered++
				if delivered > 4000 {
					t.Fatal("unbounded certificate exchange")
				}
				if f.Header.Kind == wire.Certificate {
					certs++
				}
				for _, role := range m.SortedParticipants() {
					slot := role.RouteSlot
					if slot == f.Header.SenderSlot || f.Header.RecipientSlot != 0 && f.Header.RecipientSlot != slot {
						continue
					}
					frames, e := bridges[slot].Receive(f)
					if e != nil {
						t.Fatal(e)
					}
					queue = append(queue, frames...)
					if f.Header.Kind == wire.Certificate {
						again, e := bridges[slot].Receive(f)
						if e != nil || len(again) != 0 {
							t.Fatal("certificate replay")
						}
					}
				}
			}
			next := make([]*frost.Config, len(m.Next.Members))
			var public PublicContext
			for _, role := range m.Participants {
				cfg, p, e := bridges[role.RouteSlot].Driver().Result()
				if e != nil {
					t.Fatal(e)
				}
				if role.NewReceiver {
					next[role.NextSlot-1] = cfg
					public = p
				} else if cfg != nil {
					t.Fatal("retired member received private result")
				}
			}
			if public.RootPoint != old.RootPoint || public.ChainCode != old.ChainCode || certs == 0 {
				t.Fatal("root changed or certificates absent")
			}
			signEverySubset(t, next, tc.t)
		})
	}
}

func TestCertifiedNativeRefresh(t *testing.T) {
	old, cfgs := bridgeFixture(t)
	m, old, _ := driverManifest(t, old, []int{0, 1, 2}, 2, []int{0, 1, 2})
	m.Operation = manifest.Refresh
	_, keys := testkit.Fixture(t, 8)
	bridges := make([]*adapter.Bridge, 3)
	for i := range bridges {
		seq := uint32(0)
		next := func() uint32 { seq++; return seq }
		b, e := adapter.NewRefreshBridge(m, uint16(i+1), keys[uint16(i+1)], certificateLog{}, next, cfgs[i], old.RootID)
		if e != nil {
			t.Fatal(e)
		}
		bridges[i] = b
		t.Cleanup(b.Driver().Stop)
	}
	queue := []wire.Frame{}
	closed := map[int]bool{}
	deadline := time.Now().Add(10 * time.Second)
	turn := 0
	for len(closed) < len(bridges) || len(queue) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("certified refresh timeout")
		}
		progress := false
		for i, b := range bridges {
			if closed[i] {
				continue
			}
			select {
			case msg, ok := <-b.Driver().Outgoing():
				progress = true
				if !ok {
					closed[i] = true
					b.Driver().OutputClosed()
					continue
				}
				frames, e := b.Outgoing(msg)
				if e != nil {
					t.Fatal(e)
				}
				queue = append(queue, frames...)
			default:
			}
		}
		if len(queue) > 0 {
			progress = true
			index := 0
			if turn%2 == 1 {
				index = len(queue) - 1
			}
			turn++
			f := queue[index]
			queue = append(queue[:index], queue[index+1:]...)
			for i, b := range bridges {
				if uint16(i+1) == f.Header.SenderSlot || f.Header.RecipientSlot != 0 && f.Header.RecipientSlot != uint16(i+1) {
					continue
				}
				frames, e := b.Receive(f)
				if e != nil {
					t.Fatal(e)
				}
				queue = append(queue, frames...)
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	next := make([]*frost.Config, 3)
	changed := false
	for i, b := range bridges {
		cfg, p, e := b.Driver().RefreshResult()
		if e != nil {
			t.Fatal(e)
		}
		if p.RootPoint != old.RootPoint || p.ChainCode != old.ChainCode {
			t.Fatal("refresh changed HD root")
		}
		public := old
		public.Shares = p.VerificationShares
		public.Epoch++
		if _, e = ImportLocal(public, uint16(i+1), cfg); e != nil {
			t.Fatal(e)
		}
		next[i] = cfg
		if !cfg.PrivateShare.Equal(cfgs[i].PrivateShare) {
			changed = true
		}
	}
	if !changed {
		t.Fatal("refresh did not update shares")
	}
	signEverySubset(t, next, 2)
}
