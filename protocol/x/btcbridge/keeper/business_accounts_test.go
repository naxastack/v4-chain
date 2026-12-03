package keeper

import (
	"encoding/json"
	"errors"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
)

type depositAddressAccounts struct {
	perpError error
}

func (a *depositAddressAccounts) EnsureSpotSubaccount(ctx sdk.Context, owner string) (satypes.SubaccountId, bool, error) {
	ctx.EventManager().EmitEvent(sdk.NewEvent("test_spot_opened"))
	return satypes.SubaccountId{Owner: owner, Number: 1}, true, nil
}

func (a *depositAddressAccounts) EnsureDefaultPerpetualSubaccount(_ sdk.Context, owner string) (satypes.SubaccountId, bool, error) {
	return satypes.SubaccountId{Owner: owner}, a.perpError == nil, a.perpError
}

func TestRequestDepositAddressRollsBackWhenAccountOpeningFails(t *testing.T) {
	ctx, k, cfg := registryFixture(t, 100)
	conflict := errors.New("default account conflict")
	accounts := &depositAddressAccounts{perpError: conflict}
	server := NewMsgServerImpl(k.WithBusinessSubaccounts(accounts))
	msg := &types.MsgRequestDepositAddress{Sender: cfg.Entries[0].Recipient, Network: "regtest", RuleVersion: 1}

	eventsBefore := len(ctx.EventManager().Events())
	_, err := server.RequestDepositAddress(ctx, msg)
	require.ErrorIs(t, err, conflict)
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	requireDepositStatus(t, ctx, k, msg.Sender, "NotRequested", 0)

	accounts.perpError = nil
	response, err := server.RequestDepositAddress(ctx, msg)
	require.NoError(t, err)
	require.True(t, response.Created)
	committed := len(ctx.EventManager().Events())
	require.Greater(t, committed, eventsBefore)
	requireDepositStatus(t, ctx, k, msg.Sender, "Requested", response.Address.RequestId)

	accounts.perpError = conflict
	_, err = server.RequestDepositAddress(ctx, msg)
	require.ErrorIs(t, err, conflict)
	require.Len(t, ctx.EventManager().Events(), committed)
	requireDepositStatus(t, ctx, k, msg.Sender, "Requested", response.Address.RequestId)
}

func TestRequestDepositAddressRejectsBeforeWritingAddress(t *testing.T) {
	ctx, k, cfg := registryFixture(t, 100)
	server := NewMsgServerImpl(k)
	sender := cfg.Entries[0].Recipient
	eventsBefore := len(ctx.EventManager().Events())

	_, err := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{
		Sender: sender, Network: "signet", RuleVersion: 1,
	})
	require.ErrorIs(t, err, types.ErrNetwork)
	_, err = server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{
		Sender: sender, Network: "regtest", RuleVersion: 2,
	})
	require.ErrorIs(t, err, types.ErrNetwork)
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	requireDepositStatus(t, ctx, k, sender, "NotRequested", 0)

	params, err := k.ModuleParams(ctx)
	require.NoError(t, err)
	params.Enabled = false
	encoded, err := json.Marshal(params)
	require.NoError(t, err)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, encoded)
	_, err = server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{
		Sender: sender, Network: "regtest", RuleVersion: 1,
	})
	require.ErrorIs(t, err, types.ErrDisabled)
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	requireDepositStatus(t, ctx, k, sender, "NotRequested", 0)
}

func requireDepositStatus(t *testing.T, ctx sdk.Context, k Keeper, sender string, status string, requestID uint64) {
	t.Helper()
	query, err := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{
		Recipient: sender, Network: "regtest",
	})
	require.NoError(t, err)
	require.Equal(t, status, query.Address.Status)
	require.Equal(t, requestID, query.Address.RequestId)
}
