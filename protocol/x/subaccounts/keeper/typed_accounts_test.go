package keeper_test

import (
	"math/big"
	"testing"

	"github.com/cosmos/gogoproto/proto"
	indexermanager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	testutil "github.com/dydxprotocol/v4-chain/protocol/testutil/util"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAllocateBusinessSubaccount(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := "dydx1x2hd82qerp7lc0kf5cs3yekftupkrl620te6u2"

	spotID, err := k.AllocateBusinessSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.NoError(t, err)
	require.Equal(t, uint32(1), spotID.Number)

	_, err = k.AllocateBusinessSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.ErrorIs(t, err, types.ErrAccountTypeAlreadyExists)
	require.Equal(t, uint32(2), k.GetNextBusinessSubaccountNumber(ctx, owner))

	collisionOwner := owner + "1"
	k.SetSubaccount(ctx, types.Subaccount{
		Id: &types.SubaccountId{Owner: collisionOwner, Number: 1},
		AssetPositions: []*types.AssetPosition{
			testutil.CreateSingleAssetPosition(0, big.NewInt(1)),
		},
	})
	k.SetNextBusinessSubaccountNumber(ctx, collisionOwner, 1)

	thirdID, err := k.AllocateBusinessSubaccount(ctx, collisionOwner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.NoError(t, err)
	require.Equal(t, uint32(2), thirdID.Number)
}

func TestAllocateBusinessSubaccountRejectsInvalidAndExhaustedTypes(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := "dydx1x2hd82qerp7lc0kf5cs3yekftupkrl620te6u2"

	_, err := k.AllocateBusinessSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_PERPETUAL)
	require.ErrorIs(t, err, types.ErrInvalidAccountType)

	k.SetNextBusinessSubaccountNumber(ctx, owner, types.MaxSubaccountIdNumber+1)
	_, err = k.AllocateBusinessSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.ErrorIs(t, err, types.ErrSubaccountNumberExhausted)
}

func TestEnsureSpotRejectsCorruptMappingAndExhaustedNumbers(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	spot := types.AccountType_ACCOUNT_TYPE_SPOT
	perp := types.AccountType_ACCOUNT_TYPE_PERPETUAL
	neighbor := "dydx1x2hd82qerp7lc0kf5cs3yekftupkrl620te6u2"
	neighborSpot := types.Subaccount{
		Id:          &types.SubaccountId{Owner: neighbor, Number: 1},
		AccountType: spot,
		AssetPositions: []*types.AssetPosition{
			testutil.CreateSingleAssetPosition(0, big.NewInt(7)),
		},
	}
	neighborPerp := types.Subaccount{
		Id:          &types.SubaccountId{Owner: neighbor, Number: 0},
		AccountType: perp,
		AssetPositions: []*types.AssetPosition{
			testutil.CreateSingleAssetPosition(0, big.NewInt(9)),
		},
	}
	k.SetSubaccount(ctx, neighborSpot)
	k.SetSubaccount(ctx, neighborPerp)
	k.SetTypedSubaccount(ctx, neighbor, spot, *neighborSpot.Id)

	requireUntouched := func() {
		t.Helper()
		gotSpot := k.GetSubaccount(ctx, *neighborSpot.Id)
		gotPerp := k.GetSubaccount(ctx, *neighborPerp.Id)
		require.Equal(t, spot, gotSpot.AccountType)
		require.Equal(t, neighborSpot.AssetPositions[0].Quantums.String(), gotSpot.AssetPositions[0].Quantums.String())
		require.Equal(t, perp, gotPerp.AccountType)
		require.Equal(t, neighborPerp.AssetPositions[0].Quantums.String(), gotPerp.AssetPositions[0].Quantums.String())
		mapped, ok := k.GetTypedSubaccount(ctx, neighbor, spot)
		require.True(t, ok)
		require.Equal(t, *neighborSpot.Id, mapped)
	}

	t.Run("mapping points at number zero", func(t *testing.T) {
		owner := neighbor + "0"
		perpAccount := types.Subaccount{
			Id:          &types.SubaccountId{Owner: owner, Number: 0},
			AccountType: perp,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(4)),
			},
		}
		k.SetSubaccount(ctx, perpAccount)
		k.SetTypedSubaccount(ctx, owner, spot, *perpAccount.Id)

		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorContains(t, err, "invalid SPOT account mapping")
		_, _, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.ErrorContains(t, err, "conflicts with SPOT mapping")
		got := k.GetSubaccount(ctx, *perpAccount.Id)
		require.Equal(t, perp, got.AccountType)
		require.Equal(t, "4", got.AssetPositions[0].Quantums.String())
		requireUntouched()
	})

	t.Run("mapping points at another owner", func(t *testing.T) {
		owner := neighbor + "1"
		k.SetTypedSubaccount(ctx, owner, spot, *neighborSpot.Id)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorContains(t, err, "invalid SPOT account mapping")
		require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, types.SubaccountId{Owner: owner, Number: 1}).AccountType)
		requireUntouched()
	})

	t.Run("mapping points at a missing account", func(t *testing.T) {
		owner := neighbor + "2"
		missing := types.SubaccountId{Owner: owner, Number: 4}
		k.SetTypedSubaccount(ctx, owner, spot, missing)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorContains(t, err, "invalid SPOT account mapping")
		require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, missing).AccountType)
		require.Equal(t, missing, func() types.SubaccountId {
			id, ok := k.GetTypedSubaccount(ctx, owner, spot)
			require.True(t, ok)
			return id
		}())
		requireUntouched()
	})

	t.Run("mapping points at a perpetual account", func(t *testing.T) {
		owner := neighbor + "3"
		other := types.Subaccount{
			Id:          &types.SubaccountId{Owner: owner, Number: 5},
			AccountType: perp,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(11)),
			},
		}
		k.SetSubaccount(ctx, other)
		k.SetTypedSubaccount(ctx, owner, spot, *other.Id)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorContains(t, err, "invalid SPOT account mapping")
		got := k.GetSubaccount(ctx, *other.Id)
		require.Equal(t, perp, got.AccountType)
		require.Equal(t, "11", got.AssetPositions[0].Quantums.String())
		requireUntouched()
	})

	t.Run("mapping number above maximum", func(t *testing.T) {
		owner := neighbor + "4"
		bad := types.SubaccountId{Owner: owner, Number: types.MaxSubaccountIdNumber + 1}
		k.SetTypedSubaccount(ctx, owner, spot, bad)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorContains(t, err, "invalid SPOT account mapping")
		requireUntouched()
	})

	t.Run("numbers exhausted", func(t *testing.T) {
		owner := neighbor + "5"
		kept := types.Subaccount{
			Id:          &types.SubaccountId{Owner: owner, Number: 0},
			AccountType: perp,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(3)),
			},
		}
		k.SetSubaccount(ctx, kept)
		k.SetNextBusinessSubaccountNumber(ctx, owner, types.MaxSubaccountIdNumber+1)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorIs(t, err, types.ErrSubaccountNumberExhausted)
		_, ok := k.GetTypedSubaccount(ctx, owner, spot)
		require.False(t, ok)
		got := k.GetSubaccount(ctx, *kept.Id)
		require.Equal(t, perp, got.AccountType)
		require.Equal(t, "3", got.AssetPositions[0].Quantums.String())
		require.Equal(t, uint32(types.MaxSubaccountIdNumber+1), k.GetNextBusinessSubaccountNumber(ctx, owner))
		requireUntouched()
	})

	t.Run("last number is occupied", func(t *testing.T) {
		owner := neighbor + "6"
		occupied := types.Subaccount{
			Id:          &types.SubaccountId{Owner: owner, Number: types.MaxSubaccountIdNumber},
			AccountType: spot,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(8)),
			},
		}
		k.SetSubaccount(ctx, occupied)
		k.SetNextBusinessSubaccountNumber(ctx, owner, types.MaxSubaccountIdNumber)
		_, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.False(t, created)
		require.ErrorIs(t, err, types.ErrSubaccountNumberExhausted)
		got := k.GetSubaccount(ctx, *occupied.Id)
		require.Equal(t, spot, got.AccountType)
		require.Equal(t, "8", got.AssetPositions[0].Quantums.String())
		_, ok := k.GetTypedSubaccount(ctx, owner, spot)
		require.False(t, ok)
		requireUntouched()
	})
}

func TestEnsureRejectsCorruptMappingBytes(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := "dydx1x2hd82qerp7lc0kf5cs3yekftupkrl620te6u2"
	neighbor := owner + "n"
	spot := types.AccountType_ACCOUNT_TYPE_SPOT
	perp := types.AccountType_ACCOUNT_TYPE_PERPETUAL
	neighborSpot := types.SubaccountId{Owner: neighbor, Number: 1}
	neighborPerp := types.SubaccountId{Owner: neighbor, Number: 0}
	k.SetSubaccount(ctx, types.Subaccount{Id: &neighborSpot, AccountType: spot})
	k.SetSubaccount(ctx, types.Subaccount{Id: &neighborPerp, AccountType: perp})
	k.SetTypedSubaccount(ctx, neighbor, spot, neighborSpot)
	k.SetNextBusinessSubaccountNumber(ctx, owner, 6)
	raw := []byte{0x0a, 0x05}
	k.SetTypedSubaccountBytes(ctx, owner, spot, raw)

	_, created, err := k.EnsureSpotSubaccount(ctx, owner)
	require.False(t, created)
	require.ErrorContains(t, err, "invalid ACCOUNT_TYPE_SPOT account mapping")
	_, created, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
	require.False(t, created)
	require.ErrorContains(t, err, "invalid ACCOUNT_TYPE_SPOT account mapping")
	_, err = k.AllocateBusinessSubaccount(ctx, owner, spot)
	require.ErrorContains(t, err, "invalid ACCOUNT_TYPE_SPOT account mapping")

	require.Equal(t, uint32(6), k.GetNextBusinessSubaccountNumber(ctx, owner))
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, types.SubaccountId{Owner: owner, Number: 0}).AccountType)
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, types.SubaccountId{Owner: owner, Number: 6}).AccountType)
	require.Equal(t, spot, k.GetSubaccount(ctx, neighborSpot).AccountType)
	require.Equal(t, perp, k.GetSubaccount(ctx, neighborPerp).AccountType)
	mapped, ok := k.GetTypedSubaccount(ctx, neighbor, spot)
	require.True(t, ok)
	require.Equal(t, neighborSpot, mapped)
	require.Equal(t, raw, k.GetTypedSubaccountBytes(ctx, owner, spot))

	alice := constants.AliceAccAddress.String()
	k.SetSubaccount(ctx, types.Subaccount{
		Id:          &types.SubaccountId{Owner: alice, Number: 0},
		AccountType: perp,
	})
	k.SetTypedSubaccountBytes(ctx, alice, spot, raw)
	response, err := k.BusinessAccounts(ctx, &types.QueryBusinessAccountsRequest{Owner: alice})
	require.Nil(t, response)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Equal(t, perp, k.GetSubaccount(ctx, types.SubaccountId{Owner: alice, Number: 0}).AccountType)
	require.Equal(t, raw, k.GetTypedSubaccountBytes(ctx, alice, spot))
}

func spotCreatedFor(
	t *testing.T,
	events []*indexermanager.IndexerTendermintEvent,
	owner string,
) int {
	t.Helper()
	count := 0
	for _, event := range events {
		if event.Subtype != "spot_account" {
			continue
		}
		var decoded spot.BusinessAccountEventV1
		require.NoError(t, proto.Unmarshal(event.DataBytes, &decoded))
		if decoded.Account != nil && decoded.Account.Owner == owner && decoded.Transition == "created" {
			count++
		}
	}
	return count
}

func TestEnsureCreatesOnlyMissingBusinessAccount(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	spotKind := types.AccountType_ACCOUNT_TYPE_SPOT
	perpKind := types.AccountType_ACCOUNT_TYPE_PERPETUAL
	events := k.GetIndexerEventManager()

	t.Run("spot already mapped", func(t *testing.T) {
		owner := sampletest.AccAddress()
		spotID := types.SubaccountId{Owner: owner, Number: 2}
		k.SetSubaccount(ctx, types.Subaccount{
			Id:          &spotID,
			AccountType: spotKind,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(5)),
			},
		})
		k.SetTypedSubaccount(ctx, owner, spotKind, spotID)
		k.SetNextBusinessSubaccountNumber(ctx, owner, 3)
		events.ClearEvents(ctx)

		got, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, spotID, got)
		require.Equal(t, uint32(3), k.GetNextBusinessSubaccountNumber(ctx, owner))
		require.Zero(t, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))

		before := len(ctx.EventManager().Events())
		perpID, created, err := k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, uint32(0), perpID.Number)
		perp := k.GetSubaccount(ctx, perpID)
		require.Equal(t, perpKind, perp.AccountType)
		require.Empty(t, perp.AssetPositions)
		require.Empty(t, perp.PerpetualPositions)
		require.Equal(t, before+1, len(ctx.EventManager().Events()))
		require.Equal(t, "default_perpetual_account_created", ctx.EventManager().Events()[before].Type)
		require.Zero(t, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))

		before = len(ctx.EventManager().Events())
		got, created, err = k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, spotID, got)
		_, created, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, before, len(ctx.EventManager().Events()))
		require.Equal(t, uint32(3), k.GetNextBusinessSubaccountNumber(ctx, owner))
		require.Equal(t, "5", k.GetSubaccount(ctx, spotID).AssetPositions[0].Quantums.String())
		require.Empty(t, k.GetSubaccount(ctx, perpID).AssetPositions)
	})

	t.Run("perpetual already open", func(t *testing.T) {
		owner := sampletest.AccAddress()
		perpID := types.SubaccountId{Owner: owner, Number: 0}
		k.SetSubaccount(ctx, types.Subaccount{
			Id:          &perpID,
			AccountType: perpKind,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(9)),
			},
		})
		events.ClearEvents(ctx)
		before := len(ctx.EventManager().Events())

		got, created, err := k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, perpID, got)
		require.Equal(t, before, len(ctx.EventManager().Events()))

		spotID, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, uint32(1), spotID.Number)
		require.Equal(t, spotKind, k.GetSubaccount(ctx, spotID).AccountType)
		require.Equal(t, uint32(2), k.GetNextBusinessSubaccountNumber(ctx, owner))
		require.Equal(t, 1, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))

		again, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, spotID, again)
		require.Equal(t, 1, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))
		require.Equal(t, "9", k.GetSubaccount(ctx, perpID).AssetPositions[0].Quantums.String())
	})

	t.Run("neither then repeat", func(t *testing.T) {
		owner := sampletest.AccAddress()
		events.ClearEvents(ctx)
		before := len(ctx.EventManager().Events())
		spotID, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, uint32(1), spotID.Number)
		perpID, created, err := k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, uint32(0), perpID.Number)
		require.Equal(t, perpKind, k.GetSubaccount(ctx, perpID).AccountType)
		require.Empty(t, k.GetSubaccount(ctx, perpID).AssetPositions)
		require.Equal(t, before+1, len(ctx.EventManager().Events()))
		require.Equal(t, 1, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))
		require.Equal(t, uint32(2), k.GetNextBusinessSubaccountNumber(ctx, owner))

		_, created, err = k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		_, created, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, before+1, len(ctx.EventManager().Events()))
		require.Equal(t, 1, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))
		require.Equal(t, uint32(2), k.GetNextBusinessSubaccountNumber(ctx, owner))
	})

	t.Run("occupied numbers stay", func(t *testing.T) {
		owner := sampletest.AccAddress()
		explicit := types.SubaccountId{Owner: owner, Number: 1}
		otherPerp := types.SubaccountId{Owner: owner, Number: 3}
		k.SetSubaccount(ctx, types.Subaccount{
			Id:          &explicit,
			AccountType: spotKind,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(6)),
			},
		})
		k.SetSubaccount(ctx, types.Subaccount{
			Id:          &otherPerp,
			AccountType: perpKind,
			AssetPositions: []*types.AssetPosition{
				testutil.CreateSingleAssetPosition(0, big.NewInt(8)),
			},
		})
		events.ClearEvents(ctx)
		spotID, created, err := k.EnsureSpotSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, uint32(2), spotID.Number)
		_, created, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, perpKind, k.GetSubaccount(ctx, types.SubaccountId{Owner: owner, Number: 0}).AccountType)
		require.Equal(t, "6", k.GetSubaccount(ctx, explicit).AssetPositions[0].Quantums.String())
		require.Equal(t, "8", k.GetSubaccount(ctx, otherPerp).AssetPositions[0].Quantums.String())
		require.Equal(t, spotKind, k.GetSubaccount(ctx, explicit).AccountType)
		require.Equal(t, perpKind, k.GetSubaccount(ctx, otherPerp).AccountType)
		require.Equal(t, uint32(3), k.GetNextBusinessSubaccountNumber(ctx, owner))
		require.Equal(t, 1, spotCreatedFor(t, events.ProduceBlock(ctx).Events, owner))
	})
}

func TestSpotWriteThenPerpetualConflictDiscardsCache(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := sampletest.AccAddress()
	spotKind := types.AccountType_ACCOUNT_TYPE_SPOT
	zero := types.SubaccountId{Owner: owner, Number: 0}
	k.SetSubaccount(ctx, types.Subaccount{
		Id:          &zero,
		AccountType: spotKind,
		AssetPositions: []*types.AssetPosition{
			testutil.CreateSingleAssetPosition(0, big.NewInt(4)),
		},
	})
	k.GetIndexerEventManager().ClearEvents(ctx)
	before := len(ctx.EventManager().Events())
	cache, _ := ctx.CacheContext()

	id, created, err := k.EnsureSpotSubaccount(cache, owner)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, uint32(1), id.Number)
	_, _, err = k.EnsureDefaultPerpetualSubaccount(cache, owner)
	require.ErrorContains(t, err, "conflicts with ACCOUNT_TYPE_SPOT")

	_, ok := k.GetTypedSubaccount(ctx, owner, spotKind)
	require.False(t, ok)
	require.Equal(t, uint32(1), k.GetNextBusinessSubaccountNumber(ctx, owner))
	kept := k.GetSubaccount(ctx, zero)
	require.Equal(t, spotKind, kept.AccountType)
	require.Equal(t, "4", kept.AssetPositions[0].Quantums.String())
	discarded := k.GetSubaccount(ctx, types.SubaccountId{Owner: owner, Number: 1})
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, discarded.AccountType)
	require.Empty(t, discarded.AssetPositions)
	require.Equal(t, before, len(ctx.EventManager().Events()))
	require.Zero(t, spotCreatedFor(t, k.GetIndexerEventManager().ProduceBlock(ctx).Events, owner))
}

func TestGetAllTypedSubaccountsRejectsCorruptBytes(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := sampletest.AccAddress()
	spotKind := types.AccountType_ACCOUNT_TYPE_SPOT
	id := types.SubaccountId{Owner: owner, Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: spotKind})
	k.SetTypedSubaccount(ctx, owner, spotKind, id)

	got, err := k.GetAllTypedSubaccounts(ctx)
	require.NoError(t, err)
	require.Equal(t, []types.TypedSubaccount{{
		Owner: owner, AccountType: spotKind, SubaccountId: &id,
	}}, got)

	raw := []byte{0x0a, 0x05}
	corruptOwner := owner + "x"
	k.SetTypedSubaccountBytes(ctx, corruptOwner, spotKind, raw)
	_, err = k.GetAllTypedSubaccounts(ctx)
	require.ErrorContains(t, err, "invalid ACCOUNT_TYPE_SPOT account mapping for "+corruptOwner)
	require.Equal(t, raw, k.GetTypedSubaccountBytes(ctx, corruptOwner, spotKind))
	kept, ok := k.GetTypedSubaccount(ctx, owner, spotKind)
	require.True(t, ok)
	require.Equal(t, id, kept)
}
