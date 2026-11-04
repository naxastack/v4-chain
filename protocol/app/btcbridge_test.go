package app_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	abci "github.com/cometbft/cometbft/abci/types"
	tmtypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/stretchr/testify/require"
)

func btcHeader(parent wire.BlockHeader, salt byte) wire.BlockHeader {
	h := wire.BlockHeader{Version: 4, PrevBlock: parent.BlockHash(), Timestamp: parent.Timestamp.Add(time.Minute), Bits: parent.Bits}
	h.MerkleRoot[0] = salt
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}
func btcRaw(h wire.BlockHeader) []byte { var b bytes.Buffer; _ = h.Serialize(&b); return b.Bytes() }
func btcApp(t *testing.T, cap uint32) *app.TestApp {
	return app.NewTestAppBuilder(t).WithGenesisDocFn(func() tmtypes.GenesisDoc {
		g := app.DefaultGenesis()
		g.GenesisTime = time.Unix(2000000000, 0)
		app.UpdateGenesisDocWithAppStateForModule(&g, func(s *types.GenesisState) {
			*s = *types.DefaultGenesis()
			s.Params.Enabled = true
			s.Params.MaxRecords = cap
		})
		return g
	}).Build()
}
func TestBtcBridgeAppDefaultDisabledAndRoutedQuery(t *testing.T) {
	tApp := app.NewTestAppBuilder(t).Build()
	ctx := tApp.InitChain()
	out, e := keeper.NewQueryServer(tApp.App.BtcBridgeKeeper).Status(ctx, &types.QueryStatusRequest{})
	require.NoError(t, e)
	require.False(t, out.Params.Enabled)
	require.False(t, out.Ready)
	require.False(t, out.IssuanceReady)
	msg := &types.MsgSubmitHeaders{Sender: constants.AliceAccAddress.String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(btcHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, 1))}}
	handler := tApp.App.MsgServiceRouter().Handler(msg)
	require.NotNil(t, handler)
	_, e = handler(ctx, msg)
	require.ErrorIs(t, e, types.ErrDisabled)
	req := &types.QueryStatusRequest{}
	data, e := tApp.App.AppCodec().Marshal(req)
	require.NoError(t, e)
	response, e := tApp.App.GRPCQueryRouter().Route("/dydxprotocol.btcbridge.Query/Status")(ctx, &abci.RequestQuery{Data: data})
	require.NoError(t, e)
	var decoded types.QueryStatusResponse
	require.NoError(t, tApp.App.AppCodec().Unmarshal(response.Value, &decoded))
	require.False(t, decoded.Ready)
}
func TestBtcBridgeSignedDeliveryAndRollback(t *testing.T) {
	tApp := btcApp(t, 100)
	ctx := tApp.InitChain()
	a := btcHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	msg := &types.MsgSubmitHeaders{Sender: constants.AliceAccAddress.String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(a)}}
	tx := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: msg.Sender, Gas: 5000000}, msg)
	ctx = tApp.AdvanceToBlock(2, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000001, 0), DeliverTxsOverride: [][]byte{tx.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.NotEmpty(t, r.TxResults)
		require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
		return false
	}})
	s, e := tApp.App.BtcBridgeKeeper.Status(ctx)
	require.NoError(t, e)
	require.Equal(t, int32(1), s.Tip.Height)
	b := btcHeader(a, 2)
	valid := &types.MsgSubmitHeaders{Sender: msg.Sender, Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(b)}}
	bad := &types.MsgSubmitHeaders{Sender: msg.Sender, Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(b)}}
	bad.Headers[0][72] = 0
	bad.Headers[0][73] = 0
	bad.Headers[0][74] = 0
	bad.Headers[0][75] = 0
	tx = app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: msg.Sender, Gas: 5000000}, valid, bad)
	ctx = tApp.AdvanceToBlock(3, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000002, 0), DeliverTxsOverride: [][]byte{tx.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.NotZero(t, r.TxResults[0].Code)
		return false
	}})
	s, e = tApp.App.BtcBridgeKeeper.Status(ctx)
	require.NoError(t, e)
	require.Equal(t, int32(1), s.Tip.Height)
}
func TestBtcBridgeRecoverySurvivesSuccessfulDelivery(t *testing.T) {
	tApp := btcApp(t, 1)
	ctx := tApp.InitChain()
	h := btcHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	msg := &types.MsgSubmitHeaders{Sender: constants.AliceAccAddress.String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(h)}}
	tx := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: msg.Sender, Gas: 5000000}, msg)
	ctx = tApp.AdvanceToBlock(2, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000001, 0), DeliverTxsOverride: [][]byte{tx.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
		return false
	}})
	s, e := keeper.NewQueryServer(tApp.App.BtcBridgeKeeper).Status(ctx, &types.QueryStatusRequest{})
	require.NoError(t, e)
	require.True(t, s.RecoveryRequired)
	require.False(t, s.Ready)
	require.Equal(t, uint32(0), s.Tip.Height)
}

func TestBtcBridgeSignerAndChainDomainAreEnforced(t *testing.T) {
	tApp := btcApp(t, 100)
	ctx := tApp.InitChain()
	h := btcHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	msg := &types.MsgSubmitHeaders{Sender: constants.AliceAccAddress.String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(h)}}
	for _, wrongSigner := range []bool{true, false} {
		signer := constants.BobAccAddress.String()
		signCtx := ctx
		if !wrongSigner {
			signer = msg.Sender
			signCtx = ctx.WithChainID("different-naxa-chain")
		}
		tx := app.MustMakeCheckTx(signCtx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: signer, Gas: 5000000}, msg)
		result := tApp.CheckTx(tx)
		require.NotZero(t, result.Code, "wrong signer/chain was accepted")
	}
	s, e := tApp.App.BtcBridgeKeeper.Status(ctx)
	require.NoError(t, e)
	require.Equal(t, int32(0), s.Tip.Height)
}
