package keeper_test

import (
	"errors"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/dtypes"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/dydxprotocol/v4-chain/protocol/mocks"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sample "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	sendingtypes "github.com/dydxprotocol/v4-chain/protocol/x/sending/types"
	subkeeper "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/keeper"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Assert the actual node provider supports the typed endpoint port.
var _ interface {
	BusinessAccountRef(sdk.Context, satypes.SubaccountId) *spot.AccountRef
} = (*subkeeper.Keeper)(nil)

func TestBankSpotDepositEventsRetainLegacyAndRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success and cache rollback", true: "failed transfer"}[fail], func(t *testing.T) {
			provider := &mocks.SubaccountsKeeper{}
			var transferErr error
			if fail {
				transferErr = errors.New("bank failure")
			}
			provider.On("DepositFundsFromBankToSubaccount", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(transferErr)
			provider.On("BusinessAccountRef", mock.Anything, mock.Anything).Return(&spot.AccountRef{
				Owner:       constants.MsgDepositToSubaccount_Alice_To_Carl_Num0_750.Recipient.Owner,
				Number:      constants.MsgDepositToSubaccount_Alice_To_Carl_Num0_750.Recipient.Number,
				AccountType: uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT),
				EndpointKind: "subaccount",
			})
			ks := keepertest.SendingKeepersWithSubaccountsKeeper(t, provider)
			manager := ks.SendingKeeper.GetIndexerEventManager()
			manager.ClearEvents(ks.Ctx)
			child, commit := ks.Ctx.CacheContext()
			msg := constants.MsgDepositToSubaccount_Alice_To_Carl_Num0_750
			err := ks.SendingKeeper.ProcessDepositToSubaccount(child, &msg)
			if fail {
				require.ErrorIs(t, err, transferErr)
				require.Empty(t, manager.ProduceBlock(child).Events)
				return
			}
			require.NoError(t, err)
			counts := map[string]int{}
			for _, e := range manager.ProduceBlock(child).Events {
				counts[e.Subtype]++
				if e.Subtype != "spot_transfer" {
					continue
				}
				var event spot.BusinessTransferEventV1
				require.NoError(t, proto.Unmarshal(e.DataBytes, &event))
				require.True(t, event.LegacyTransferEmitted)
				require.Equal(t, "bank", event.Sender.EndpointKind)
				require.Equal(t, msg.Sender, event.Sender.Owner)
				require.Equal(t, msg.Recipient.Owner, event.Recipient.Owner)
				require.Equal(t, uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT), event.Recipient.AccountType)
				require.Equal(t, "750000000", event.AmountQuantums)
			}
			require.Equal(t, 1, counts["transfer"])
			require.Equal(t, 1, counts["spot_transfer"])
			require.Empty(t, manager.ProduceBlock(ks.Ctx).Events)
			commit()
			require.Len(t, manager.ProduceBlock(ks.Ctx).Events, 2)
		})
	}
}

func TestTypedTransferEventsDisabledForSpotToPerpetual(t *testing.T) {
	ks := keepertest.SendingKeepers(t)
	ks.Ctx = ks.Ctx.WithBlockHeight(5)
	sa := ks.SubaccountsKeeper.(*subkeeper.Keeper)
	require.NoError(t, keepertest.CreateUsdcAsset(ks.Ctx, ks.AssetsKeeper))
	require.NoError(t, ks.AssetsKeeper.CreateAssetPolicy(ks.Ctx, assettypes.AssetPolicyUsdc))
	owner := sample.AccAddress()
	from := satypes.SubaccountId{Owner: owner, Number: 1}
	to := satypes.SubaccountId{Owner: owner, Number: 2}
	sa.SetSubaccount(ks.Ctx, satypes.Subaccount{
		Id: &from, AccountType: satypes.AccountType_ACCOUNT_TYPE_SPOT,
		AssetPositions: []*satypes.AssetPosition{{AssetId: 0, Quantums: dtypes.NewInt(100), StatefulReservedQuantums: dtypes.ZeroInt()}},
	})
	sa.SetTypedSubaccount(ks.Ctx, owner, satypes.AccountType_ACCOUNT_TYPE_SPOT, from)
	sa.SetSubaccount(ks.Ctx, satypes.Subaccount{
		Id: &to, AccountType: satypes.AccountType_ACCOUNT_TYPE_PERPETUAL,
		AssetPositions: []*satypes.AssetPosition{{AssetId: 0, Quantums: dtypes.NewInt(1), StatefulReservedQuantums: dtypes.ZeroInt()}},
	})

	err := ks.SendingKeeper.ProcessTransfer(ks.Ctx, &sendingtypes.Transfer{Sender: from, Recipient: to, AssetId: 0, Amount: 25})
	require.ErrorIs(t, err, satypes.ErrTypedTransferRouteNotAllowed)
	fromSa := sa.GetSubaccount(ks.Ctx, from)
	toSa := sa.GetSubaccount(ks.Ctx, to)
	require.Equal(t, int64(100), fromSa.GetUsdcPosition().Int64())
	require.Equal(t, int64(1), toSa.GetUsdcPosition().Int64())
}

func TestSpotBankWithdrawalEventsRetainLegacyAndRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			provider := &mocks.SubaccountsKeeper{}
			var failure error
			if fail {
				failure = errors.New("withdrawal failure")
			}
			provider.On("WithdrawFundsFromSubaccountToBank", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(failure)
			provider.On("BusinessAccountRef", mock.Anything, mock.Anything).Return(&spot.AccountRef{
				Owner:        constants.MsgWithdrawFromSubaccount_Carl_Num0_To_Alice_750.Sender.Owner,
				Number:       1,
				AccountType:  uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT),
				EndpointKind: "subaccount",
			})
			ks := keepertest.SendingKeepersWithSubaccountsKeeper(t, provider)
			m := ks.SendingKeeper.GetIndexerEventManager()
			m.ClearEvents(ks.Ctx)
			msg := constants.MsgWithdrawFromSubaccount_Carl_Num0_To_Alice_750
			msg.Sender.Number = 1
			child, commit := ks.Ctx.CacheContext()
			e := ks.SendingKeeper.ProcessWithdrawFromSubaccount(child, &msg)
			if fail {
				require.ErrorIs(t, e, failure)
				require.Empty(t, m.ProduceBlock(child).Events)
				return
			}
			require.NoError(t, e)
			counts := map[string]int{}
			for _, e := range m.ProduceBlock(child).Events {
				counts[e.Subtype]++
				if e.Subtype == "spot_transfer" {
					var v spot.BusinessTransferEventV1
					require.NoError(t, proto.Unmarshal(e.DataBytes, &v))
					require.Equal(t, uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT), v.Sender.AccountType)
					require.Equal(t, msg.Sender.Owner, v.Sender.Owner)
					require.Equal(t, msg.Recipient, v.Recipient.Owner)
					require.Equal(t, "bank", v.Recipient.EndpointKind)
				}
			}
			require.Equal(t, 1, counts["transfer"])
			require.Equal(t, 1, counts["spot_transfer"])
			commit()
		})
	}
}
