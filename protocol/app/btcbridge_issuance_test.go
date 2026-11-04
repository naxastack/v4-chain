package app_test

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	abci "github.com/cometbft/cometbft/abci/types"
	tmtypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/stretchr/testify/require"
)

func btcDepositHeader(parent wire.BlockHeader, tx *wire.MsgTx) wire.BlockHeader {
	h := btcHeader(parent, 77)
	h.MerkleRoot = tx.TxHash()
	h.Nonce = 0
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}

// This signed BaseApp fixture is synthetic regtest-header material, not a live
// Bitcoin network, wallet, or multi-validator consensus acceptance test.
func TestBtcCreditSignedCombinedTransaction(t *testing.T) {
	for _, outputs := range []int{1, 2} {
		for _, rollback := range []bool{false, true} {
			t.Run(fmt.Sprintf("outputs_%d/%s", outputs, map[bool]string{false: "success", true: "later_message_rollback"}[rollback]), func(t *testing.T) {
				alice, bob := constants.AliceAccAddress.String(), constants.BobAccAddress.String()
				var registry types.RegistryConfig
				// Use the existing persisted restart/AppHash checker, including the
				// no-CheckTx replica. This is SDK replay, not a Comet voting network.
				testApp := app.NewTestAppBuilder(t).
					WithNonDeterminismChecksEnabled(true).
					WithCrashingAppCheckTxNonDeterminismChecksEnabled(true).
					WithAppOptions(map[string]interface{}{"btc-observer-enabled": false}).
					WithGenesisDocFn(func() tmtypes.GenesisDoc {
						g := app.DefaultGenesis()
						g.GenesisTime = time.Unix(2000000000, 0)
						asset, policy, metadata := types.IsolatedTestBTCAsset()
						app.UpdateGenesisDocWithAppStateForModule(&g, func(s *assettypes.GenesisState) {
							// The legacy shared fixture has only USDC. Fill its unused ID1 explicitly
							// inside this fixture; never replace an existing asset or shared genesis.
							if len(s.Assets) == 1 {
								s.Assets = append(s.Assets, assettypes.Asset{Id: 1, Symbol: "ADV", Denom: "adv-test", DenomExponent: -6, AtomicResolution: -6})
								s.AssetPolicies = append(s.AssetPolicies, assettypes.AssetPolicy{AssetId: 1, Status: assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, WithdrawalsEnabled: true})
								s.AssetPolicyStates = append(s.AssetPolicyStates, assettypes.AssetPolicyState{AssetId: 1, PolicyVersion: 1, LifecycleVersion: 1})
							}
							require.Len(t, s.Assets, 2, "test BTC ID2 must be unused")
							s.Assets = append(s.Assets, asset)
							s.AssetPolicies = append(s.AssetPolicies, policy)
							s.AssetPolicyStates = append(s.AssetPolicyStates, assettypes.AssetPolicyState{AssetId: 2, PolicyVersion: 1, LifecycleVersion: 1})
						})
						app.UpdateGenesisDocWithAppStateForModule(&g, func(s *banktypes.GenesisState) { s.DenomMetadata = append(s.DenomMetadata, metadata) })
						registry = types.DefaultRegistryConfig(g.ChainID)
						registry.Enabled = true
						registry.Generators = []string{alice}
						script := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
						registry.Entries = []types.ApprovedAddress{{Recipient: alice, Script: script, CustodyKeyId: "test-root", DerivationReference: "test-alice", GenerationReference: "test-approved", KeyEpoch: 1, RuleVersion: 1}}
						registry.ControlScripts = [][]byte{script}
						app.UpdateGenesisDocWithAppStateForModule(&g, func(s *types.GenesisState) {
							*s = *types.DefaultGenesis()
							s.Params.Enabled = true
							s.Params.Evidence.Enabled = true
							s.Params.Issuance = types.DefaultIssuanceParams()
							s.Params.Issuance.Enabled = true
							s.Registry = &types.RegistryGenesis{Config: registry}
						})
						return g
					}).Build()
				ctx := testApp.InitChain()
				require.Equal(t, "disabled", testApp.App.BitcoinObserverStatus().Phase)
				require.False(t, testApp.App.BitcoinObserverStatus().Running)
				deliver := func(height uint32, signer string, success bool, msgs ...sdk.Msg) {
					signed := app.MustMakeCheckTx(ctx, testApp.App, app.MustMakeCheckTxOptions{AccAddressForSigning: signer, Gas: 10000000, FeeAmt: constants.TestFeeCoins_5Cents}, msgs...)
					ctx = testApp.AdvanceToBlock(height, app.AdvanceToBlockOptions{BlockHash: bytes.Repeat([]byte{byte(height)}, 32), BlockTime: time.Unix(2000000000+int64(height), 0), DeliverTxsOverride: [][]byte{signed.Tx}, ValidateFinalizeBlock: func(_ sdk.Context, _ abci.RequestFinalizeBlock, r abci.ResponseFinalizeBlock) bool {
						require.NotEmpty(t, r.TxResults)
						if success {
							require.Zero(t, r.TxResults[0].Code, r.TxResults[0].Log)
						} else {
							require.NotZero(t, r.TxResults[0].Code)
						}
						return false
					}})
				}
				deliver(2, alice, true, &types.MsgRequestDepositAddress{Sender: alice, Network: "regtest", RuleVersion: 1})
				address, e := keeper.NewQueryServer(testApp.App.BtcBridgeKeeper).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
				require.NoError(t, e)
				deliver(3, alice, true, &types.MsgFinalizeDepositAddress{Sender: alice, Network: "regtest", RuleVersion: 1, RequestId: address.Address.RequestId, Evidence: registry.Entries[0]})
				previous := wire.NewMsgTx(2)
				previous.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{99}}, nil, nil))
				previous.AddTxOut(wire.NewTxOut(2000, []byte{0x51}))
				deposit := wire.NewMsgTx(2)
				deposit.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: previous.TxHash()}, nil, nil))
				deposit.AddTxOut(wire.NewTxOut(1000, registry.Entries[0].Script))
				if outputs == 2 {
					deposit.AddTxOut(wire.NewTxOut(1000, registry.Entries[0].Script))
				}
				a := btcDepositHeader(chaincfg.RegressionNetParams.GenesisBlock.Header, previous)
				b := btcDepositHeader(a, deposit)
				tip := btcHeader(b, 78)
				deliver(4, bob, true, &types.MsgSubmitHeaders{Sender: bob, Network: "regtest", RuleVersion: 1, Headers: [][]byte{btcRaw(a), btcRaw(b), btcRaw(tip)}})
				g := chaincfg.RegressionNetParams.GenesisHash
				makeProof := func(tx *wire.MsgTx, h wire.BlockHeader) *types.MsgSubmitTxEvidence {
					var raw bytes.Buffer
					require.NoError(t, tx.Serialize(&raw))
					id := h.BlockHash()
					return &types.MsgSubmitTxEvidence{Sender: bob, Network: "regtest", RuleVersion: 1, BitcoinGenesis: g[:], BlockHash: id[:], RawTx: raw.Bytes()}
				}
				ah, bh := a.BlockHash(), b.BlockHash()
				aid, bid := previous.TxHash(), deposit.TxHash()
				credit := &types.MsgCreditDeposit{Sender: bob, TxRef: &types.TxEvidenceRef{BitcoinGenesis: g[:], BlockHash: bh[:], Txid: bid[:]}, PrevoutRefs: []types.TxEvidenceRef{{BitcoinGenesis: g[:], BlockHash: ah[:], Txid: aid[:]}}, RuleVersion: 1}
				msgs := []sdk.Msg{makeProof(previous, a), makeProof(deposit, b), credit}
				if outputs == 2 {
					second := *credit
					second.Vout = 1
					msgs = append(msgs, &second)
				}
				if rollback {
					bad := *credit
					bad.Vout = uint32(outputs)
					msgs = append(msgs, &bad)
				}
				deliver(5, bob, !rollback, msgs...)
				amount := testApp.App.BankKeeper.GetBalance(ctx, constants.AliceAccAddress, "naxabtc").Amount.Int64()
				want := int64(1000 * outputs)
				if rollback {
					want = 0
				}
				require.Equal(t, want, amount)
				require.Equal(t, want, testApp.App.BankKeeper.GetSupply(ctx, "naxabtc").Amount.Int64())
				q := keeper.NewQueryServer(testApp.App.BtcBridgeKeeper)
				_, e = q.Credit(ctx, &types.QueryCreditRequest{BitcoinGenesis: g[:], Txid: bid[:]})
				if rollback {
					require.Error(t, e)
				} else {
					require.NoError(t, e)
				}
				if outputs == 2 {
					_, e = q.Credit(ctx, &types.QueryCreditRequest{BitcoinGenesis: g[:], Txid: bid[:], Vout: 1})
					if rollback {
						require.Error(t, e)
					} else {
						require.NoError(t, e)
					}
				}
				require.Equal(t, "disabled", testApp.App.BitcoinObserverStatus().Phase)
				t.Logf("SDK restart/no-CheckTx AppHash checks enabled; BTC disabled; rollback=%t supply=%d commit_hash=%x", rollback, want, testApp.App.LastCommitID().Hash)
			})
		}
	}
}
