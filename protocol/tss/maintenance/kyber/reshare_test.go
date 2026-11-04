package kyber

import (
	"crypto/rand"
	"encoding/json"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/sample"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

func driverManifest(t *testing.T, ctx PublicContext, next []int, threshold int, selected []int) (manifest.Manifest, PublicContext, map[string][]byte) {
	t.Helper()
	base, _ := testkit.Fixture(t, 8)
	auth := map[string][]byte{}
	for i := range base.Next.Members {
		secret := sample.ScalarUnit(rand.Reader, curve.Secp256k1{})
		raw, err := secret.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		pub, err := secret.ActOnBase().MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		member := &base.Next.Members[i]
		member.DKGAuthPublic = pub
		auth[member.NodeID] = raw
	}
	m := base
	m.Operation = manifest.Reshare
	m.OldEpoch = ctx.Epoch
	m.NextEpoch = ctx.Epoch + 1
	m.RootPoint = append([]byte(nil), ctx.RootPoint[:]...)
	m.ChainCode = append([]byte(nil), ctx.ChainCode[:]...)
	m.Old = manifest.Committee{RequiredSigners: ctx.Required}
	for i := range ctx.Shares {
		v := base.Next.Members[i]
		v.Slot = uint16(i + 1)
		m.Old.Members = append(m.Old.Members, v)
	}
	m.Next = manifest.Committee{RequiredSigners: uint16(threshold)}
	for i, index := range next {
		v := base.Next.Members[index]
		v.Slot = uint16(i + 1)
		m.Next.Members = append(m.Next.Members, v)
	}
	m.Participants = nil
	for _, index := range selected {
		v := m.Old.Members[index]
		r := manifest.RoleMember{RouteSlot: uint16(len(m.Participants) + 1), NodeID: v.NodeID, OldSlot: v.Slot, OldDealer: true}
		for _, n := range m.Next.Members {
			if n.NodeID == v.NodeID {
				r.NewReceiver = true
				r.NextSlot = n.Slot
			}
		}
		m.Participants = append(m.Participants, r)
	}
	for _, v := range m.Next.Members {
		found := false
		for _, r := range m.Participants {
			if r.NodeID == v.NodeID {
				found = true
			}
		}
		if !found {
			m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(len(m.Participants) + 1), NodeID: v.NodeID, NextSlot: v.Slot, NewReceiver: true})
		}
	}
	ctx.NetworkID = m.NetworkID
	ctx.RootID = [32]byte{7}
	ctx.Committee = m.Old
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	return m, ctx, auth
}

type delivery struct {
	from uint16
	out  Outbound
}

func runDrivers(t *testing.T, m manifest.Manifest, ctx PublicContext, auth map[string][]byte, configs []*frost.Config, lifo bool) ([]*frost.Config, PublicContext) {
	t.Helper()
	drivers := map[uint16]*ReshareDriver{}
	var pending []delivery
	for _, r := range m.Participants {
		var cfg *frost.Config
		if r.OldDealer {
			cfg = configs[r.OldSlot-1]
		}
		d, err := NewReshareDriver(m, ctx, r.RouteSlot, auth[r.NodeID], cfg)
		if err != nil {
			t.Fatal(err)
		}
		drivers[r.RouteSlot] = d
		t.Cleanup(d.Stop)
	}
	for _, r := range m.Participants {
		out, err := drivers[r.RouteSlot].Start()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range out {
			pending = append(pending, delivery{r.RouteSlot, p})
		}
	}
	delivered := 0
	for len(pending) > 0 {
		index := 0
		if lifo {
			index = len(pending) - 1
		}
		item := pending[index]
		pending = append(pending[:index], pending[index+1:]...)
		for _, r := range m.Participants {
			if item.out.Recipient != 0 && item.out.Recipient != r.RouteSlot {
				continue
			}
			out, err := drivers[r.RouteSlot].Receive(item.out.Payload, item.from, item.out.Recipient)
			if err != nil {
				t.Fatalf("delivery from=%d to=%d: %v", item.from, r.RouteSlot, err)
			}
			duplicate, err := drivers[r.RouteSlot].Receive(item.out.Payload, item.from, item.out.Recipient)
			if err != nil || len(duplicate) != 0 {
				t.Fatal("duplicate not idempotent")
			}
			for _, p := range out {
				pending = append(pending, delivery{r.RouteSlot, p})
			}
		}
		delivered++
		if delivered > 256 {
			t.Fatal("unbounded protocol")
		}
	}
	next := make([]*frost.Config, len(m.Next.Members))
	var public PublicContext
	for _, r := range m.Participants {
		cfg, p, err := drivers[r.RouteSlot].Result()
		if err != nil {
			t.Fatalf("result node=%s: %v", r.NodeID, err)
		}
		if r.NewReceiver {
			next[r.NextSlot-1] = cfg
			if public.Epoch != 0 {
				a, _ := json.Marshal(public)
				b, _ := json.Marshal(p)
				if string(a) != string(b) {
					t.Fatal("public state differs")
				}
			}
			public = p
		} else if cfg != nil {
			t.Fatal("retired dealer received new private config")
		}
	}
	return next, public
}
func TestReshareDriverMatrixAndOutOfOrder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		next    []int
		t       int
		dealers []int
	}{
		{"replace", []int{0, 1, 3}, 2, []int{0, 1, 2}},
		{"all-new", []int{3, 4, 5}, 2, []int{0, 1, 2}},
		{"grow-raise", []int{0, 1, 2, 3}, 3, []int{0, 1, 2}},
		{"raise", []int{0, 1, 2}, 3, []int{0, 1, 2}},
		{"fixed-old-quorum", []int{0, 1, 2}, 2, []int{0, 1}},
	} {
		for _, lifo := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/FIFO", true: "/LIFO"}[lifo], func(t *testing.T) {
				ctx, configs := bridgeFixture(t)
				m, ctx, auth := driverManifest(t, ctx, tc.next, tc.t, tc.dealers)
				next, p := runDrivers(t, m, ctx, auth, configs, lifo)
				if p.RootPoint != ctx.RootPoint || p.ChainCode != ctx.ChainCode || p.RootID != ctx.RootID || p.Epoch != ctx.Epoch+1 {
					t.Fatal("maintained root identity changed")
				}
				for i, cfg := range next {
					if _, err := ImportLocal(p, uint16(i+1), cfg); err != nil {
						t.Fatal(err)
					}
				}
				signEverySubset(t, next, tc.t)
			})
		}
	}
}

func signEverySubset(t *testing.T, configs []*frost.Config, required int) {
	t.Helper()
	for mask := 1; mask < (1 << len(configs)); mask++ {
		var selected []*frost.Config
		var ids []party.ID
		for i, cfg := range configs {
			if mask&(1<<i) != 0 {
				selected = append(selected, cfg)
				ids = append(ids, cfg.ID)
			}
		}
		if len(selected) != required {
			continue
		}
		handlers := map[party.ID]*protocol.MultiHandler{}
		closed := map[party.ID]bool{}
		message := make([]byte, 32)
		message[0] = 42
		binding := make([]byte, 32)
		if _, err := rand.Read(binding); err != nil {
			t.Fatal(err)
		}
		for _, cfg := range selected {
			h, err := protocol.NewMultiHandler(frost.Sign(cfg, ids, message), binding)
			if err != nil {
				t.Fatal("native signing entry refused")
			}
			handlers[cfg.ID] = h
		}
		deadline := time.Now().Add(10 * time.Second)
		for len(closed) != len(handlers) {
			if time.Now().After(deadline) {
				for _, h := range handlers {
					h.Stop()
				}
				t.Fatal("native signing timed out")
			}
			progressed := false
			for id, h := range handlers {
				if closed[id] {
					continue
				}
				select {
				case msg, ok := <-h.Listen():
					progressed = true
					if !ok {
						closed[id] = true
						continue
					}
					for other, target := range handlers {
						if other != id && (msg.To == "" || msg.To == other) {
							target.Accept(msg)
						}
					}
				default:
				}
			}
			if !progressed {
				time.Sleep(time.Millisecond)
			}
		}
		for _, h := range handlers {
			result, err := h.Result()
			h.Stop()
			if err != nil {
				t.Fatal("native signing failed")
			}
			sig, ok := result.(frost.Signature)
			if !ok || !sig.Verify(configs[0].PublicKey, message) {
				t.Fatal("native signature invalid")
			}
		}
	}
	ids := make([]party.ID, required-1)
	for i := range ids {
		ids[i] = configs[i].ID
	}
	h, err := protocol.NewMultiHandler(frost.Sign(configs[0], ids, make([]byte, 32)), make([]byte, 32))
	if err == nil {
		h.Stop()
		t.Fatal("native signer accepted below threshold")
	}
}

func TestReshareDriverContinuousGrowthShrinkAndThreshold(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	m, ctx, auth := driverManifest(t, ctx, []int{0, 1, 2, 3}, 3, []int{0, 1, 2})
	grown, public := runDrivers(t, m, ctx, auth, configs, true)
	signEverySubset(t, grown, 3)
	next := m
	next.Old = m.Next
	next.Next = m.Old
	next.OldEpoch = public.Epoch
	next.NextEpoch = public.Epoch + 1
	next.SessionID[1]++
	next.Participants = nil
	for i, v := range next.Old.Members {
		role := manifest.RoleMember{RouteSlot: uint16(i + 1), NodeID: v.NodeID, OldDealer: true, OldSlot: v.Slot}
		for _, n := range next.Next.Members {
			if n.NodeID == v.NodeID {
				role.NewReceiver = true
				role.NextSlot = n.Slot
			}
		}
		next.Participants = append(next.Participants, role)
	}
	if err := next.Validate(); err != nil {
		t.Fatal(err)
	}
	reduced, last := runDrivers(t, next, public, auth, grown, true)
	signEverySubset(t, reduced, 2)
	if last.RootID != ctx.RootID || last.RootPoint != ctx.RootPoint || last.ChainCode != ctx.ChainCode || last.Epoch != 3 {
		t.Fatal("continuous maintenance changed root")
	}
}
func TestReshareDriverRejectsBindingsAndCorruption(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	m, ctx, auth := driverManifest(t, ctx, []int{0, 1, 2}, 2, []int{0, 1, 2})
	if _, err := NewReshareDriver(m, ctx, 1, auth[m.Participants[1].NodeID], configs[0]); err == nil {
		t.Fatal("wrong authentication secret accepted")
	}
	wrong := ctx
	wrong.RootID = [32]byte{}
	if _, err := NewReshareDriver(m, wrong, 1, auth[m.Participants[0].NodeID], configs[0]); err == nil {
		t.Fatal("missing root identity accepted")
	}
	a, err := NewReshareDriver(m, ctx, 1, auth[m.Participants[0].NodeID], configs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	b, err := NewReshareDriver(m, ctx, 2, auth[m.Participants[1].NodeID], configs[1])
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	packets, err := a.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Start(); err != nil {
		t.Fatal(err)
	}
	for _, out := range packets {
		if out.Recipient == 2 {
			var p packet
			if err := json.Unmarshal(out.Payload, &p); err != nil {
				t.Fatal(err)
			}
			p.Deal.Signature[0] ^= 1
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.Receive(raw, 1, 2); err == nil {
				t.Fatal("bad native signature accepted")
			}
			if _, _, err := b.Result(); err == nil {
				t.Fatal("failed driver returned candidate")
			}
			return
		}
	}
	t.Fatal("missing private deal")
}
