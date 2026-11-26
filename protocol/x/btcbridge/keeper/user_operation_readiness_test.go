package keeper

import (
	"bytes"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestUserOperationReadinessReadOnly(t *testing.T) {
	ctx, k, _ := registryFixture(t, 100)
	q := NewQueryServer(k)
	if _, e := q.UserOperationReadiness(ctx, nil); status.Code(e) != codes.InvalidArgument {
		t.Fatal(e)
	}
	before, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	a, e := q.UserOperationReadiness(ctx, &types.QueryUserOperationReadinessRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if a.ChainId != ctx.ChainID() || a.Height != ctx.BlockHeight() || a.AddressRootReady || a.RedemptionFenceReady || a.AddressRootReason == "" || a.RedemptionFenceReason == "" {
		t.Fatal(a)
	}
	after, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	x, _ := before.Marshal()
	y, _ := after.Marshal()
	if !bytes.Equal(x, y) {
		t.Fatal("readiness mutated state")
	}
}

func TestUserOperationReadinessRootMaintenance(t *testing.T) {
	ctx, k, msg := derivedAddressFixture(t)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, msg); e != nil {
		t.Fatal(e)
	}
	q := NewQueryServer(k)
	a, e := q.UserOperationReadiness(ctx, &types.QueryUserOperationReadinessRequest{})
	if e != nil || !a.AddressRootReady {
		t.Fatal(a, e)
	}
	ctx.KVStore(k.storeKey).Set(append([]byte("btc/tss/v1/active-task/"), msg.WalletId...), []byte("active"))
	a, e = q.UserOperationReadiness(ctx, &types.QueryUserOperationReadinessRequest{})
	if e != nil || a.AddressRootReady || a.AddressRootReason == "" {
		t.Fatal(a, e)
	}
}
