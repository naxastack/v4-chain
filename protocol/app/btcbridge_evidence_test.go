package app_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	abci "github.com/cometbft/cometbft/abci/types"
	tmtypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// This is an in-process signed BaseApp fixture, not a live network or T03 vote test.
func btcEvidenceSignedFixture(t *testing.T) (*app.TestApp, sdk.Context, *types.MsgSubmitTxEvidence, []byte) {
	t.Helper()
	tApp := app.NewTestAppBuilder(t).WithGenesisDocFn(func() tmtypes.GenesisDoc {
		g := app.DefaultGenesis()
		g.GenesisTime = time.Unix(2000000000, 0)
		app.UpdateGenesisDocWithAppStateForModule(&g, func(s *types.GenesisState) {
			*s = *types.DefaultGenesis()
			s.Params.Enabled = true
			s.Params.Evidence.Enabled = true
		})
		return g
	}).Build()
	ctx := tApp.InitChain()
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{9}}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(1000, []byte{0x51}))
	var raw bytes.Buffer
	require.NoError(t, tx.Serialize(&raw))
	a := btcHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	a.MerkleRoot = tx.TxHash()
	a.Nonce = 0
	for {
		hash := a.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(a.Bits)) <= 0 {
			break
		}
		a.Nonce++
	}
	b := btcHeader(a, 2)
	sender := constants.AliceAccAddress.String()
	headers := &types.MsgSubmitHeaders{Sender: sender, Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(a), btcRaw(b)}}
	signed := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: sender, Gas: 5000000}, headers)
	ctx = tApp.AdvanceToBlock(2, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000001, 0), DeliverTxsOverride: [][]byte{signed.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.NotEmpty(t, r.TxResults)
		require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
		return false
	}})
	hash := a.BlockHash()
	genesis := chaincfg.RegressionNetParams.GenesisHash
	id := tx.TxHash()
	return tApp, ctx, &types.MsgSubmitTxEvidence{Sender: sender, Network: "regtest", RuleVersion: 1, BitcoinGenesis: genesis[:], BlockHash: hash[:], RawTx: raw.Bytes()}, id[:]
}

func TestBtcEvidenceSignedDeliveryAndRoutedQuery(t *testing.T) {
	tApp, ctx, msg, id := btcEvidenceSignedFixture(t)
	tx := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: msg.Sender, Gas: 5000000}, msg)
	_, _, simulateErr := tApp.App.Simulate(tx.Tx)
	require.NoError(t, simulateErr)
	ctx = tApp.AdvanceToBlock(3, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000002, 0), DeliverTxsOverride: [][]byte{tx.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.NotEmpty(t, r.TxResults)
		require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
		return false
	}})
	req := &types.QueryTxEvidenceRequest{Network: "regtest", Ref: &types.TxEvidenceRef{BitcoinGenesis: msg.BitcoinGenesis, BlockHash: msg.BlockHash, TxIndex: 0, Txid: id}}
	data, e := tApp.App.AppCodec().Marshal(req)
	require.NoError(t, e)
	route := tApp.App.GRPCQueryRouter().Route("/dydxprotocol.btcbridge.Query/TxEvidence")
	require.NotNil(t, route)
	result, e := route(ctx, &abci.RequestQuery{Data: data})
	require.NoError(t, e)
	var out types.QueryTxEvidenceResponse
	require.NoError(t, tApp.App.AppCodec().Unmarshal(result.Value, &out))
	require.True(t, out.Evidence.Confirmed)
	require.False(t, out.Evidence.IssuanceReady)
	require.Equal(t, "UNBOUND_INCLUSION_CANDIDATE", out.Evidence.PositionBinding)
}

func TestBtcEvidenceSignedOuterRollbackAndSigner(t *testing.T) {
	tApp, ctx, msg, id := btcEvidenceSignedFixture(t)
	wrong := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: constants.BobAccAddress.String(), Gas: 5000000}, msg)
	require.NotZero(t, tApp.CheckTx(wrong).Code)
	bad := *msg
	bad.RawTx = append(bytes.Clone(msg.RawTx), 0)
	signed := app.MustMakeCheckTx(ctx, tApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: msg.Sender, Gas: 5000000}, msg, &bad)
	ctx = tApp.AdvanceToBlock(3, app.AdvanceToBlockOptions{BlockTime: time.Unix(2000000002, 0), DeliverTxsOverride: [][]byte{signed.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
		require.NotEmpty(t, r.TxResults)
		require.NotZero(t, r.TxResults[0].Code)
		return false
	}})
	_, e := keeper.NewQueryServer(tApp.App.BtcBridgeKeeper).TxEvidence(ctx, &types.QueryTxEvidenceRequest{Network: "regtest", Ref: &types.TxEvidenceRef{BitcoinGenesis: msg.BitcoinGenesis, BlockHash: msg.BlockHash, TxIndex: 0, Txid: id}})
	require.Equal(t, codes.NotFound, status.Code(e))
}
