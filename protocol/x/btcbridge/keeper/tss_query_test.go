package keeper

import (
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestTSSQueryBoundaries(t *testing.T) {
	ctx, k := fixture(t)
	q := NewQueryServer(k)
	for _, req := range []*types.QueryTSSStateRequest{nil, {WalletId: []byte{1}}, {TaskId: []byte{1}}, {AfterSequence: 1}} {
		if _, e := q.TSSState(ctx, req); e == nil {
			t.Fatal("invalid query accepted")
		}
	}
	out, e := q.TSSState(ctx, &types.QueryTSSStateRequest{})
	if e != nil || len(out.Tasks) != 0 || out.LastSequence != 0 || out.Height != ctx.BlockHeight() {
		t.Fatal(out, e)
	}
}

func TestTSSQueryCurrentAndPendingAreIndependent(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	current, ok, e := k.CurrentTSSCommittee(ctx, m.WalletId)
	if e != nil || !ok {
		t.Fatal("active fixture", e)
	}
	out, e := NewQueryServer(k).TSSState(ctx, &types.QueryTSSStateRequest{WalletId: m.WalletId})
	if e != nil {
		t.Fatal(e)
	}
	if out.Current == nil || out.Current.Version != current.Version || out.Current.Algorithm != current.Algorithm || len(out.Current.Members) != len(current.Members) || out.Pending != nil {
		t.Fatal("missing pending erased current", out)
	}
	next := current
	next.Version++
	next.Epoch++
	next.Status = "Candidate"
	if e = k.ProposeTSSConfig(ctx, types.MsgProposeTSSConfig{Authority: m.Authority, ExpectedVersion: current.Version, Committee: &next}); e != nil {
		t.Fatal(e)
	}
	out, e = NewQueryServer(k).TSSState(ctx, &types.QueryTSSStateRequest{WalletId: m.WalletId})
	if e != nil {
		t.Fatal(e)
	}
	if out.Current == nil || out.Pending == nil || out.Current == out.Pending || out.Current.Version != current.Version || out.Pending.Version != next.Version {
		t.Fatal("pending replaced current", out)
	}
}
