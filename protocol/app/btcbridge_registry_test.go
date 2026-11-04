package app_test

import (
	"bytes"
	abci "github.com/cometbft/cometbft/abci/types"
	tmtypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestBtcRegistrySignedLifecycleAndOuterRollback(t *testing.T) {
	alice, bob := constants.AliceAccAddress.String(), constants.BobAccAddress.String()
	var cfg types.RegistryConfig
	a := app.NewTestAppBuilder(t).WithGenesisDocFn(func() tmtypes.GenesisDoc {
		g := app.DefaultGenesis()
		g.GenesisTime = time.Unix(2000000000, 0)
		cfg = types.DefaultRegistryConfig(g.ChainID)
		cfg.Enabled = true
		cfg.Generators = []string{alice}
		for i, owner := range []string{alice, bob} {
			s := append([]byte{0, 20}, bytes.Repeat([]byte{byte(i + 1)}, 20)...)
			cfg.Entries = append(cfg.Entries, types.ApprovedAddress{Recipient: owner, Script: s, CustodyKeyId: "app-test-root", DerivationReference: []string{"path-a", "path-b"}[i], GenerationReference: []string{"proof-a", "proof-b"}[i], KeyEpoch: 1, RuleVersion: 1})
			cfg.ControlScripts = append(cfg.ControlScripts, s)
		}
		app.UpdateGenesisDocWithAppStateForModule(&g, func(s *types.GenesisState) {
			*s = *types.DefaultGenesis()
			s.Params.Enabled = true
			s.Registry = &types.RegistryGenesis{Config: cfg}
		})
		return g
	}).Build()
	ctx := a.InitChain()
	require.True(t, a.App.BankKeeper.GetSupply(ctx, "naxabtc-regtest").Amount.IsZero())
	// Commit the empty setup blocks before the explicit-ID delivery checks.
	ctx = a.AdvanceToBlock(2, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000001, 0)})
	request := &types.MsgRequestDepositAddress{Sender: alice, Network: "regtest", RuleVersion: 1}
	wrong := app.MustMakeCheckTx(ctx, a.App, app.MustMakeCheckTxOptions{AccAddressForSigning: bob, Gas: 2000000, FeeAmt: constants.TestFeeCoins_5Cents}, request)
	wrongResult := a.CheckTx(wrong)
	require.NotZero(t, wrongResult.Code)
	require.Contains(t, wrongResult.Log, "pubKey does not match signer address")
	wrongDomain := app.MustMakeCheckTx(ctx.WithChainID("other-chain"), a.App, app.MustMakeCheckTxOptions{AccAddressForSigning: alice, Gas: 2000000, FeeAmt: constants.TestFeeCoins_5Cents}, request)
	wrongResult = a.CheckTx(wrongDomain)
	require.NotZero(t, wrongResult.Code)
	require.Contains(t, wrongResult.Log, "signature verification failed")
	deliver := func(height uint32, wantSuccess bool, msgs ...sdk.Msg) {
		tx := app.MustMakeCheckTx(ctx, a.App, app.MustMakeCheckTxOptions{AccAddressForSigning: alice, Gas: 2000000, FeeAmt: constants.TestFeeCoins_5Cents}, msgs...)
		check := a.CheckTx(tx)
		require.Zero(t, check.Code, check.Log)
		pending, err := keeper.NewQueryServer(a.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
		require.NoError(t, err)
		if height == 3 {
			require.Equal(t, "NotRequested", pending.Address.Status)
		} else if height < 6 {
			require.Equal(t, "Requested", pending.Address.Status)
		}
		ctx = a.AdvanceToBlock(height, app.AdvanceToBlockOptions{BlockHash: bytes.Repeat([]byte{byte(height)}, 32), BlockTime: time.Unix(2000000000+int64(height), 0), DeliverTxsOverride: [][]byte{tx.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, req abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
			require.NotEmpty(t, r.TxResults)
			t.Logf("registry delivery height=%d block_id_bytes=%d code=%d", req.Height, len(req.Hash), r.TxResults[0].Code)
			if wantSuccess {
				require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
			} else {
				require.NotZero(t, r.TxResults[0].Code)
			}
			registeredEvents := 0
			for _, ev := range r.TxResults[0].Events {
				if ev.Type == "address_registered" {
					registeredEvents++
				}
			}
			if height == 5 {
				require.Equal(t, 1, registeredEvents)
			} else {
				require.Zero(t, registeredEvents)
			}
			return false
		}})
	}
	deliver(3, true, request)
	q, e := keeper.NewQueryServer(a.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	require.NoError(t, e)
	require.Equal(t, "Requested", q.Address.Status)
	require.Empty(t, q.Address.Script)
	finalize := &types.MsgFinalizeDepositAddress{Sender: alice, Network: "regtest", RuleVersion: 1, RequestId: q.Address.RequestId, Evidence: cfg.Entries[0]}
	bad := *finalize
	bad.Evidence = finalize.Evidence
	bad.Evidence.CustodyKeyId = "wrong"
	deliver(4, false, finalize, &bad)
	q, e = keeper.NewQueryServer(a.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	require.NoError(t, e)
	require.Equal(t, "Requested", q.Address.Status)
	require.Zero(t, q.Address.RegistryVersion)
	deliver(5, true, finalize)
	q, e = keeper.NewQueryServer(a.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	require.NoError(t, e)
	require.Equal(t, "Registered", q.Address.Status)
	require.Equal(t, bytes.Repeat([]byte{5}, 32), q.Address.RegisteredBlockId)
	require.Equal(t, uint64(5), q.Address.RegisteredHeight)
	require.NotEmpty(t, q.Address.DisplayAddress)
	require.Equal(t, uint64(1), q.Address.RegistryVersion)
	require.False(t, q.Address.IssuanceReady)
	original := q.Address.ActivationCheckpoint
	deliver(6, true, finalize)
	q, e = keeper.NewQueryServer(a.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	require.NoError(t, e)
	require.Equal(t, original, q.Address.ActivationCheckpoint)
	require.Equal(t, uint64(1), q.Address.RegistryVersion)
	data, err := a.App.AppCodec().Marshal(&types.QueryDepositAddressRequest{Recipient: alice})
	require.NoError(t, err)
	resp, err := a.App.GRPCQueryRouter().Route("/dydxprotocol.btcbridge.Query/DepositAddress")(ctx, &abci.RequestQuery{Data: data})
	require.NoError(t, err)
	var decoded types.QueryDepositAddressResponse
	require.NoError(t, a.App.AppCodec().Unmarshal(resp.Value, &decoded))
	require.Equal(t, q.Address.Script, decoded.Address.Script)
	require.True(t, a.App.BankKeeper.GetSupply(ctx, "naxabtc-regtest").Amount.IsZero())
	require.True(t, a.App.BankKeeper.GetBalance(ctx, constants.AliceAccAddress, "naxabtc-regtest").Amount.IsZero())
	// Use BaseApp's real committed historical query context, not a manually
	// invented HeaderHash or a caller-supplied snapshot block ID.
	historical, err := a.App.CreateQueryContext(5, false)
	require.NoError(t, err)
	data, err = a.App.AppCodec().Marshal(&types.QueryRegistrySnapshotRequest{})
	require.NoError(t, err)
	response, err := a.App.GRPCQueryRouter().Route("/dydxprotocol.btcbridge.Query/RegistrySnapshot")(historical, &abci.RequestQuery{Data: data})
	require.NoError(t, err)
	var snapshot types.QueryRegistrySnapshotResponse
	require.NoError(t, a.App.AppCodec().Unmarshal(response.Value, &snapshot))
	require.Equal(t, uint64(5), snapshot.Snapshot.NaxaHeight)
	require.Equal(t, bytes.Repeat([]byte{5}, 32), snapshot.Snapshot.NaxaBlockId)
	require.Equal(t, uint64(1), snapshot.Snapshot.RegistryVersion)
	require.Len(t, snapshot.Addresses, 1)
	require.False(t, snapshot.IssuanceReady)
	_, err = keeper.NewQueryServer(a.App.BtcBridgeKeeper).RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{Snapshot: &snapshot.Snapshot})
	require.ErrorContains(t, err, "SnapshotUnavailable")
	_, err = a.App.CreateQueryContext(100, false)
	require.Error(t, err)
}
