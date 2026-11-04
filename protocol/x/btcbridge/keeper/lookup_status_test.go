package keeper

import (
	"bytes"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestScriptLookupStatusesMatchAcrossSnapshotModes(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	q := NewQueryServer(k)
	check := func(raw []byte, want string) {
		t.Helper()
		if e := k.SealRegistryBlock(ctx); e != nil {
			t.Fatal(e)
		}
		snapshot, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{})
		if e != nil {
			t.Fatal(e)
		}
		for _, fixed := range []bool{false, true} {
			req := &types.QueryLookupScriptRequest{Script: raw}
			if fixed {
				req.Snapshot = &snapshot.Snapshot
			}
			out, e := q.LookupScript(ctx, req)
			if e != nil || out.Address.Status != want {
				t.Fatalf("fixed=%t want=%s got=%v err=%v", fixed, want, out, e)
			}
			if fixed && (out.Snapshot == nil || out.Snapshot.RegistryVersion != snapshot.Snapshot.RegistryVersion) {
				t.Fatal("missing fixed snapshot locator")
			}
			if want == "NotRegistered" && (out.Address.Recipient != "" || len(out.Address.Script) != 0 || out.Address.RegistrationId != 0 || out.Address.IssuanceReady) {
				t.Fatal("unregistered script exposed a binding", out)
			}
			if want == "Registered" && (out.Address.Recipient != c.Entries[0].Recipient || !bytes.Equal(out.Address.Script, raw) || out.Address.RegistrationId != 1) {
				t.Fatal("registered binding changed", out)
			}
		}
	}
	address, e := q.DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
	if e != nil || address.Address.Status != "NotRequested" {
		t.Fatal("account request status changed", address, e)
	}
	check(c.Entries[0].Script, "NotRegistered")
	check(append([]byte{0, 20}, bytes.Repeat([]byte{99}, 20)...), "NotRegistered")
	request := requestAddress(t, ctx, k, c.Entries[0])
	if request.Address.Status != "Requested" {
		t.Fatal("request status changed")
	}
	check(c.Entries[0].Script, "NotRegistered")
	if _, e = finalizeAddress(ctx, k, c, request.Address.RequestId, c.Entries[0]); e != nil {
		t.Fatal(e)
	}
	check(c.Entries[0].Script, "Registered")
	check(c.Entries[1].Script, "NotRegistered")
}
