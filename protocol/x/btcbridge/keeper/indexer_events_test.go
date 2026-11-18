package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	"encoding/json"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	btc "github.com/dydxprotocol/v4-chain/protocol/indexer/btc/v1"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/eventcodec"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/dydxprotocol/v4-chain/protocol/mocks"
	tssbitcoin "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
)

func enableBTCIndexer(k Keeper) (Keeper, manager.IndexerEventManager) {
	sender := &mocks.IndexerMessageSender{}
	sender.On("Enabled").Return(true)
	m := manager.NewIndexerEventManager(sender, testBTCIndexerKey, false)
	return k.WithIndexerEvents(m), m
}
func btcEvents(t *testing.T, ctx sdk.Context, m manager.IndexerEventManager, kind string) []*manager.IndexerTendermintEvent {
	t.Helper()
	var out []*manager.IndexerTendermintEvent
	for _, e := range m.ProduceBlock(ctx).Events {
		if e.Subtype == kind {
			_, err := eventcodec.Decode(e.Subtype, e.Version, e.DataBytes)
			require.NoError(t, err)
			out = append(out, e)
		}
	}
	return out
}
func TestBTCIndexerCreditAtomicReplay(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	k, m := enableBTCIndexer(k)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		_, e := server.SubmitTxEvidence(ctx, p)
		require.NoError(t, e)
	}
	m.ClearEvents(ctx)
	child, commit := ctx.CacheContext()
	_, e := server.CreditDeposit(child, msg)
	require.NoError(t, e)
	deposits := btcEvents(t, child, m, "btc_deposit")
	require.Len(t, deposits, 1)
	var d btc.BTCDepositEventV1
	require.NoError(t, proto.Unmarshal(deposits[0].DataBytes, &d))
	require.True(t, d.CreditPresent)
	require.Equal(t, "1000", d.CreditedAmountSat)
	require.Len(t, btcEvents(t, child, m, "btc_bridge_summary"), 1)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	commit()
	m.ClearEvents(ctx)
	result, e := server.CreditDeposit(ctx, msg)
	require.NoError(t, e)
	require.True(t, result.AlreadyCredited)
	require.Empty(t, m.ProduceBlock(ctx).Events)
}

func TestBTCIndexerAddressDispatchAndReplay(t *testing.T) {
	for _, derived := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "derived"}[derived], func(t *testing.T) {
			var ctx sdk.Context
			var k Keeper
			var owner string
			var legacyConfig types.RegistryConfig
			if derived {
				var policy types.MsgConfigureTSSAddressPolicy
				ctx, k, policy = derivedAddressFixture(t)
				_, e := k.ConfigureTSSAddressPolicy(ctx, policy)
				require.NoError(t, e)
				owner = policy.Authority
			} else {
				var cfg types.RegistryConfig
				ctx, k, cfg = registryFixture(t, 100)
				owner = cfg.Entries[0].Recipient
				legacyConfig = cfg
			}
			k, m := enableBTCIndexer(k)
			msg := &types.MsgRequestDepositAddress{Sender: owner, Network: "regtest", RuleVersion: 1}
			response, e := NewMsgServerImpl(k).RequestDepositAddress(ctx, msg)
			require.NoError(t, e)
			require.Len(t, btcEvents(t, ctx, m, "btc_address"), 1)
			var event btc.BTCAddressEventV1
			require.NoError(t, proto.Unmarshal(btcEvents(t, ctx, m, "btc_address")[0].DataBytes, &event))
			require.Equal(t, response.Address.Status, event.Transition)
			require.Equal(t, owner, event.Owner)
			require.Equal(t, "regtest", event.Network)
			m.ClearEvents(ctx)
			_, e = NewMsgServerImpl(k).RequestDepositAddress(ctx, msg)
			require.NoError(t, e)
			require.Empty(t, m.ProduceBlock(ctx).Events)
			if !derived {
				_, e = k.SubmitHeaders(ctx, [][]byte{raw(mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 142))})
				require.NoError(t, e)
				_, e = finalizeAddress(ctx, k, legacyConfig, response.Address.RequestId, legacyConfig.Entries[0])
				require.NoError(t, e)
				require.Len(t, btcEvents(t, ctx, m, "btc_address"), 1)
			}
		})
	}
}
func TestBTCIndexerFailedCreditAndProofReplay(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	k, m := enableBTCIndexer(k)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		_, e := server.SubmitTxEvidence(ctx, p)
		require.NoError(t, e)
	}
	m.ClearEvents(ctx)
	_, e := server.SubmitTxEvidence(ctx, proofs[1])
	require.NoError(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	failed := k.WithIssuance(assetStub{}, bankStub{k: k, failSend: true})
	_, e = NewMsgServerImpl(failed).CreditDeposit(ctx, msg)
	require.Error(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	sum, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	require.NoError(t, e)
	require.Zero(t, sum.SupplySat)
}
func withdrawalEvent(t *testing.T, ctx sdk.Context, m manager.IndexerEventManager) *btc.BTCWithdrawalEventV1 {
	t.Helper()
	events := btcEvents(t, ctx, m, "btc_withdrawal")
	require.Len(t, events, 1)
	var v btc.BTCWithdrawalEventV1
	require.NoError(t, proto.Unmarshal(events[0].DataBytes, &v))
	return &v
}
func TestBTCIndexerRequestCancelAndPlan(t *testing.T) {
	t.Run("request cancel replay", func(t *testing.T) {
		ctx, k, msg := withdrawalFixture(t)
		k, m := enableBTCIndexer(k)
		server := NewMsgServerImpl(k)
		r, e := server.RequestWithdrawal(ctx, msg)
		require.NoError(t, e)
		require.Equal(t, "Locked", withdrawalEvent(t, ctx, m).Transition)
		require.Len(t, btcEvents(t, ctx, m, "btc_bridge_summary"), 1)
		m.ClearEvents(ctx)
		_, e = server.RequestWithdrawal(ctx, msg)
		require.NoError(t, e)
		require.Empty(t, m.ProduceBlock(ctx).Events)
		_, e = server.CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: msg.Owner, RequestId: r.Request.RequestId})
		require.NoError(t, e)
		require.Equal(t, "Canceled", withdrawalEvent(t, ctx, m).Transition)
	})
	t.Run("revoke plan authorize attempt", func(t *testing.T) {
		ctx, k, r, p := plannedSigningSDKFixture(t)
		k, m := enableBTCIndexer(k)
		server := NewMsgServerImpl(k)
		_, e := server.RevokeWithdrawalPlan(ctx, &types.MsgRevokeWithdrawalPlan{Owner: r.Owner, RequestId: r.ID[:]})
		require.NoError(t, e)
		require.NotEmpty(t, withdrawalEvent(t, ctx, m).Transition)
		m.ClearEvents(ctx)
		input := p.Inputs[0].Outpoint
		response, e := server.ProposeWithdrawalPlan(ctx, &types.MsgProposeWithdrawalPlan{Sender: r.Owner, RequestId: r.ID[:], Inputs: []types.WithdrawalOutpoint{{Txid: input.TxID[:], Vout: input.Vout}}, FeeRateSatVb: 1})
		require.NoError(t, e)
		require.Equal(t, "Planned", withdrawalEvent(t, ctx, m).Transition)
		m.ClearEvents(ctx)
		permit, e := server.AuthorizeWithdrawal(ctx, &types.MsgAuthorizeWithdrawal{Sender: r.Owner, RequestId: r.ID[:], PlanId: response.Plan.PlanId})
		require.NoError(t, e)
		require.Equal(t, "Authorized", withdrawalEvent(t, ctx, m).Transition)
		var grant redemption.SignPermit
		require.NoError(t, json.Unmarshal(permit.PermitJson, &grant))
		m.ClearEvents(ctx)
		_, e = server.StartWithdrawalSignAttempt(ctx, &types.MsgStartWithdrawalSignAttempt{Sender: r.Owner, PermitId: grant.ID[:], Signers: []uint32{1, 2}})
		require.NoError(t, e)
		event := withdrawalEvent(t, ctx, m)
		require.Equal(t, "Signing", event.Transition)
		require.Equal(t, uint64(1), event.Attempt)
	})
}
func TestBTCIndexerSettlementReorgRestoreAndBurnOnce(t *testing.T) {
	ctx, k, r, _, permit, tx, parent := signedSettlementFixture(t)
	k, m := enableBTCIndexer(k)
	server := NewMsgServerImpl(k)
	var signed bytes.Buffer
	require.NoError(t, tx.Serialize(&signed))
	_, e := server.SubmitWithdrawalSignature(ctx, &types.MsgSubmitWithdrawalSignature{Sender: r.Owner, PermitId: permit.ID[:], SignedTx: signed.Bytes()})
	require.NoError(t, e)
	require.Equal(t, "Signed", withdrawalEvent(t, ctx, m).Transition)
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(block)})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(5)
	m.ClearEvents(ctx)
	msg := settlementMessage(t, r.Owner, permit.ID, tx, block)
	_, e = server.SettleWithdrawalPayment(ctx, msg)
	require.NoError(t, e)
	v := withdrawalEvent(t, ctx, m)
	require.True(t, v.IncludedOnly)
	require.Equal(t, "0", v.BurnDeltaSat)
	require.Empty(t, btcEvents(t, ctx, m, "btc_bridge_summary"))
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(mine(block, 91))})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(6)
	m.ClearEvents(ctx)
	failed := k.WithRedemption(settlementEscrow{escrowStub: escrowStub{k: k}, failBurn: true})
	_, e = NewMsgServerImpl(failed).SettleWithdrawalPayment(ctx, msg)
	require.Error(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	_, e = server.SettleWithdrawalPayment(ctx, msg)
	require.NoError(t, e)
	v = withdrawalEvent(t, ctx, m)
	require.Equal(t, strconv.FormatUint(r.GrossSat, 10), v.BurnDeltaSat)
	require.Equal(t, "Settled", v.Transition)
	require.Len(t, btcEvents(t, ctx, m, "btc_bridge_summary"), 1)
	m.ClearEvents(ctx)
	_, e = server.SettleWithdrawalPayment(ctx, msg)
	require.NoError(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	fork1 := mine(parent, 92)
	fork2 := mine(fork1, 93)
	fork3 := mine(fork2, 94)
	ctx = ctx.WithBlockHeight(7)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3)})
	require.NoError(t, e)
	v = withdrawalEvent(t, ctx, m)
	require.True(t, v.Displaced)
	require.Equal(t, "0", v.BurnDeltaSat)
	require.NoError(t, k.ReconcileSources(ctx))
	again := mineTx(fork3, tx)
	ctx = ctx.WithBlockHeight(8)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(again), raw(mine(again, 95))})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(9)
	m.ClearEvents(ctx)
	_, e = server.SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, again))
	require.NoError(t, e)
	v = withdrawalEvent(t, ctx, m)
	require.False(t, v.Displaced)
	require.Equal(t, "0", v.BurnDeltaSat)
}
func TestBTCIndexerEndBlockSourceInvalidation(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	k, m := enableBTCIndexer(k)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		_, e := server.SubmitTxEvidence(ctx, p)
		require.NoError(t, e)
	}
	_, e := server.CreditDeposit(ctx, msg)
	require.NoError(t, e)
	fork1 := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 133)
	fork2 := mine(fork1, 134)
	fork3 := mine(fork2, 135)
	fork4 := mine(fork3, 136)
	ctx = ctx.WithBlockHeight(3)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3), raw(fork4)})
	require.NoError(t, e)
	m.ClearEvents(ctx)
	require.NoError(t, k.ReconcileSources(ctx))
	events := btcEvents(t, ctx, m, "btc_deposit")
	require.NotEmpty(t, events)
	for _, event := range events {
		require.Equal(t, manager.IndexerTendermintEvent_BLOCK_EVENT_END_BLOCK, event.GetBlockEvent())
		var d btc.BTCDepositEventV1
		require.NoError(t, proto.Unmarshal(event.DataBytes, &d))
		require.False(t, d.Active)
		require.True(t, d.CreditPresent)
	}
	sum, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	require.NoError(t, e)
	require.Equal(t, int64(1000), sum.SupplySat)
	require.Zero(t, sum.ReserveSat)
}
func TestBTCIndexerStableOrderingAndOptionalSink(t *testing.T) {
	run := func(reverse bool) [][]byte {
		ctx, k, proofs, _ := creditFixture(t)
		k, m := enableBTCIndexer(k)
		server := NewMsgServerImpl(k)
		for _, p := range proofs {
			_, e := server.SubmitTxEvidence(ctx, p)
			require.NoError(t, e)
		}
		m.ClearEvents(ctx)
		c, e := k.newBTCEventChanges(ctx, false)
		require.NoError(t, e)
		ops := []classification.Outpoint{}
		for _, p := range proofs {
			request, e := p.Core()
			require.NoError(t, e)
			ops = append(ops, classification.Outpoint{Genesis: request.Genesis, TxID: func() chainhash.Hash {
				var tx wire.MsgTx
				require.NoError(t, tx.Deserialize(bytes.NewReader(request.RawTx)))
				return tx.TxHash()
			}(), Vout: 0})
		}
		if reverse {
			ops[0], ops[1] = ops[1], ops[0]
		}
		for _, op := range ops {
			c.deposits[op] = nil
		}
		require.NoError(t, k.flushBTCEvents(ctx, c))
		var result [][]byte
		for _, e := range m.ProduceBlock(ctx).Events {
			result = append(result, e.DataBytes)
		}
		return result
	}
	require.Equal(t, run(false), run(true))
}

func TestBTCIndexerShallowInclusionRemoved(t *testing.T) {
	ctx, k, r, _, permit, tx, parent := signedSettlementFixture(t)
	k, m := enableBTCIndexer(k)
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	_, e := k.SubmitHeaders(ctx, [][]byte{raw(block)})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(5)
	_, e = NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block))
	require.NoError(t, e)
	m.ClearEvents(ctx)
	fork1 := mine(parent, 151)
	fork2 := mine(fork1, 152)
	ctx = ctx.WithBlockHeight(6)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2)})
	require.NoError(t, e)
	event := withdrawalEvent(t, ctx, m)
	require.False(t, event.IncludedOnly)
	require.Equal(t, "", event.BlockHash)
	require.Equal(t, "0", event.BurnDeltaSat)
	phase, e := k.WithdrawalSettlementPhase(ctx, permit.ID)
	require.NoError(t, e)
	require.Equal(t, redemption.PhaseAwaitingBitcoin, phase)
}

func TestBTCIndexerUnauthorizedSpendHasNoRefundOrBurn(t *testing.T) {
	ctx, k, r, _, _, tx, parent := signedSettlementFixture(t)
	k, m := enableBTCIndexer(k)
	tx.TxOut[0].Value--
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	_, e := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(mine(block, 161))})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(5)
	before, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	require.NoError(t, e)
	m.ClearEvents(ctx)
	_, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, block, r.Owner))
	require.NoError(t, e)
	sum, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	require.NoError(t, e)
	require.True(t, sum.Paused)
	require.Equal(t, before.SupplySat, sum.SupplySat)
	for _, event := range btcEvents(t, ctx, m, "btc_withdrawal") {
		var v btc.BTCWithdrawalEventV1
		require.NoError(t, proto.Unmarshal(event.DataBytes, &v))
		require.Equal(t, "0", v.BurnDeltaSat)
	}
	require.Len(t, btcEvents(t, ctx, m, "btc_bridge_summary"), 1)
	escrow, e := k.redemptionBank.WithdrawalEscrowSat(ctx)
	require.NoError(t, e)
	require.Equal(t, r.GrossSat, escrow)
}

func TestBTCIndexerSwitchDoesNotChangeConsensusGasOrState(t *testing.T) {
	run := func(enabled bool) (uint64, []byte) {
		ctx, k, proofs, msg := creditFixture(t)
		if enabled {
			k, _ = enableBTCIndexer(k)
		}
		ctx = ctx.WithGasMeter(storetypes.NewGasMeter(100000000))
		server := NewMsgServerImpl(k)
		for _, p := range proofs {
			_, e := server.SubmitTxEvidence(ctx, p)
			require.NoError(t, e)
		}
		_, e := server.CreditDeposit(ctx, msg)
		require.NoError(t, e)
		summary, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
		require.NoError(t, e)
		encoded, e := json.Marshal(summary)
		require.NoError(t, e)
		return ctx.GasMeter().GasConsumed(), encoded
	}
	offGas, offState := run(false)
	onGas, onState := run(true)
	require.Equal(t, offGas, onGas)
	require.Equal(t, offState, onState)
}

// The synthetic scalar-1 fixture can make another valid BIP340 witness for
// precisely the same payment txid. No production signing path is changed.
func alternateBTCWitness(t *testing.T, ctx sdk.Context, k Keeper, p redemption.Plan, tx *wire.MsgTx) *wire.MsgTx {
	t.Helper()
	root, e := k.LoadActiveAddressRoot(ctx, p.Inputs[0].WalletID[:], p.Inputs[0].RootID[:])
	require.NoError(t, e)
	var pub tssbitcoin.PublicRoot
	copy(pub.Point[:], root.Point)
	copy(pub.ChainCode[:], root.ChainCode)
	derived, e := tssbitcoin.DerivePath(pub, p.Inputs[0].Path)
	require.NoError(t, e)
	var secret btcec.ModNScalar
	secret.SetInt(1)
	for _, step := range derived.Steps {
		var offset btcec.ModNScalar
		offset.SetByteSlice(step.Offset[:])
		secret.Add(&offset)
	}
	key := txscript.TweakTaprootPrivKey(*btcec.PrivKeyFromScalar(&secret), nil)
	alt := tx.Copy()
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	for _, u := range p.Inputs {
		fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	}
	hashes := txscript.NewTxSigHashes(alt, fetch)
	var nonce [32]byte
	nonce[0] = 191
	for i := range alt.TxIn {
		digest, e := txscript.CalcTaprootSignatureHash(hashes, txscript.SigHashDefault, alt, i, fetch)
		require.NoError(t, e)
		sig, e := schnorr.Sign(key, digest, schnorr.CustomNonce(nonce))
		require.NoError(t, e)
		alt.TxIn[i].Witness = wire.TxWitness{sig.Serialize()}
	}
	require.Equal(t, tx.TxHash(), alt.TxHash())
	require.NotEqual(t, tx.WitnessHash(), alt.WitnessHash())
	return alt
}
func TestBTCIndexerAlternativeValidWitnessDoesNotReburn(t *testing.T) {
	ctx, k, r, p, permit, tx, parent := signedSettlementFixture(t)
	k, m := enableBTCIndexer(k)
	block := mineTx(parent, tx)
	ctx = ctx.WithBlockHeight(4)
	_, e := k.SubmitHeaders(ctx, [][]byte{raw(block), raw(mine(block, 192))})
	require.NoError(t, e)
	ctx = ctx.WithBlockHeight(5)
	_, e = NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, tx, block))
	require.NoError(t, e)
	m.ClearEvents(ctx)
	alt := alternateBTCWitness(t, ctx, k, p, tx)
	_, e = NewMsgServerImpl(k).SettleWithdrawalPayment(ctx, settlementMessage(t, r.Owner, permit.ID, alt, block))
	require.NoError(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
}
func TestBTCIndexerReconcileCollectorBoundAndCompletion(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	k, m := enableBTCIndexer(k)
	ref, _, e := msg.CoreRefs()
	require.NoError(t, e)
	var tx wire.MsgTx
	require.NoError(t, tx.Deserialize(bytes.NewReader(proofs[1].RawTx)))
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	// Pagination-only synthetic rows, not independently proven deposits.
	for i := 0; i < 129; i++ {
		op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: uint32(i)}
		out := classification.OutputFact{Outpoint: op, AmountSat: 1, Script: tx.TxOut[0].PkScript, Positions: []classification.PositionRef{{Evidence: ref, Height: 2}}}
		body, e := json.Marshal(out)
		require.NoError(t, e)
		require.NoError(t, w.Put(append([]byte(classification.Prefix+"output/"), classification.OutpointKey(op)...), body))
		require.NoError(t, issuance.ObserveSource(w, issuance.Source{Outpoint: op, AmountSat: 1, Active: true, Restricted: true}))
	}
	require.NoError(t, k.startSourceReconcile(ctx))
	changes, e := k.newBTCEventChanges(ctx, true)
	require.NoError(t, e)
	require.NoError(t, k.reconcileSources(ctx, changes))
	require.Len(t, changes.deposits, 128)
	require.NoError(t, k.flushBTCEvents(ctx, changes))
	state, e := issuance.Summary(w)
	require.NoError(t, e)
	require.True(t, state.Reconciling)
	m.ClearEvents(ctx)
	require.NoError(t, k.ReconcileSources(ctx))
	events := btcEvents(t, ctx, m, "btc_bridge_summary")
	require.Len(t, events, 1)
	require.Equal(t, manager.IndexerTendermintEvent_BLOCK_EVENT_END_BLOCK, events[0].GetBlockEvent())
	var summary btc.BTCBridgeSummaryEventV1
	require.NoError(t, proto.Unmarshal(events[0].DataBytes, &summary))
	require.False(t, summary.Reconciling)
	require.Equal(t, "0", summary.SupplySat)
}

func TestBTCIndexerExplicitDerivedRegistrationAndReplay(t *testing.T) {
	ctx, k, policy := derivedAddressFixture(t)
	_, e := k.ConfigureTSSAddressPolicy(ctx, policy)
	require.NoError(t, e)
	k, m := enableBTCIndexer(k)
	server := NewMsgServerImpl(k)
	owner := policy.Authority
	r, e := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: owner, Network: "regtest", RuleVersion: 1})
	require.NoError(t, e)
	require.Equal(t, "Requested", r.Address.Status)
	finalize := &types.MsgFinalizeDerivedDepositAddress{Sender: owner, Recipient: owner, RequestId: r.Address.RequestId}
	m.ClearEvents(ctx)
	_, e = server.FinalizeDerivedDepositAddress(ctx, finalize)
	require.Error(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	_, e = k.SubmitHeaders(ctx, [][]byte{raw(mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 201))})
	require.NoError(t, e)
	m.ClearEvents(ctx)
	result, e := server.FinalizeDerivedDepositAddress(ctx, finalize)
	require.NoError(t, e)
	events := btcEvents(t, ctx, m, "btc_address")
	require.Len(t, events, 1)
	var event btc.BTCAddressEventV1
	require.NoError(t, proto.Unmarshal(events[0].DataBytes, &event))
	require.Equal(t, "Registered", event.Transition)
	require.Equal(t, result.Address.Script, event.Script)
	require.Equal(t, result.Address.InitialKeyEpoch, event.InitialKeyEpoch)
	require.Equal(t, result.Address.DerivationPath, event.DerivationPath)
	m.ClearEvents(ctx)
	again, e := server.FinalizeDerivedDepositAddress(ctx, finalize)
	require.NoError(t, e)
	require.False(t, again.Created)
	require.Empty(t, m.ProduceBlock(ctx).Events)
}
