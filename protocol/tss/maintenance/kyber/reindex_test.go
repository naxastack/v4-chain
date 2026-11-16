package kyber

import (
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"testing"
)

func TestReshareRetainedMembersCanChangeShareSlots(t *testing.T) {
	old, configs := bridgeFixture(t)
	m, old, auth := driverManifest(t, old, []int{0, 2, 1, 3}, 3, []int{0, 1, 2})
	next, current := runDrivers(t, m, old, auth, configs, true)
	signEverySubset(t, next, 3)
	if current.RootID != old.RootID || current.RootPoint != old.RootPoint || current.ChainCode != old.ChainCode || current.Epoch != old.Epoch+1 {
		t.Fatal("reshare changed wallet identity")
	}
}

func TestReshareReplaceThenGrowReindexedMembers(t *testing.T) {
	old, configs := bridgeFixture(t)
	m, old, auth := driverManifest(t, old, []int{0, 1, 3}, 2, []int{0, 1, 2})
	replaced, current := runDrivers(t, m, old, auth, configs, true)
	grow := m
	grow.Old = m.Next
	grow.Next = m.Old
	d := m.Next.Members[2]
	d.Slot = 4
	grow.Next.Members = append(append([]manifest.Member(nil), m.Old.Members...), d)
	grow.Next.RequiredSigners = 3
	grow.OldEpoch = current.Epoch
	grow.NextEpoch = current.Epoch + 1
	grow.SessionID[1]++
	grow.Participants = nil
	for _, v := range grow.Old.Members {
		r := manifest.RoleMember{RouteSlot: uint16(len(grow.Participants) + 1), NodeID: v.NodeID, OldSlot: v.Slot, OldDealer: true}
		for _, n := range grow.Next.Members {
			if n.NodeID == v.NodeID {
				r.NewReceiver = true
				r.NextSlot = n.Slot
			}
		}
		grow.Participants = append(grow.Participants, r)
	}
	for _, v := range grow.Next.Members {
		found := false
		for _, r := range grow.Participants {
			if r.NodeID == v.NodeID {
				found = true
			}
		}
		if !found {
			grow.Participants = append(grow.Participants, manifest.RoleMember{RouteSlot: uint16(len(grow.Participants) + 1), NodeID: v.NodeID, NextSlot: v.Slot, NewReceiver: true})
		}
	}
	if e := grow.ValidateTransport(); e != nil {
		t.Fatal(e)
	}
	grown, last := runDrivers(t, grow, current, auth, replaced, true)
	signEverySubset(t, grown, 3)
	if last.RootID != old.RootID || last.RootPoint != old.RootPoint || last.ChainCode != old.ChainCode {
		t.Fatal("wallet changed after continuous maintenance")
	}
}
