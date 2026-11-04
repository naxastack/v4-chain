package keeper

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type assetStub struct{}

func (assetStub) GetAsset(_ sdk.Context, _ uint32) (assettypes.Asset, bool) {
	return assettypes.Asset{Id: 2, Symbol: "TBTC", Denom: "naxabtc", DenomExponent: -8, AtomicResolution: -8}, true
}
func (assetStub) GetAssetPolicy(_ sdk.Context, _ uint32) (assettypes.AssetPolicy, bool) {
	return assettypes.AssetPolicy{AssetId: 2, Status: assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, WithdrawalsEnabled: true}, true
}

type bankStub struct {
	k             Keeper
	failSend      bool
	initialSupply int64
}

var testSupplyKey = []byte("test/btc_supply")

func (b bankStub) ValidateBinding(sdk.Context, issuance.AssetBinding) error { return nil }
func (b bankStub) SupplySat(ctx sdk.Context) (int64, error) {
	var n int64
	raw := ctx.KVStore(b.k.storeKey).Get(testSupplyKey)
	if raw == nil {
		return b.initialSupply, nil
	}
	if json.Unmarshal(raw, &n) != nil {
		return 0, errors.New("bad supply")
	}
	return n, nil
}
func (b bankStub) MintForCredit(ctx sdk.Context, p issuance.Plan) error {
	w := sdkWriter{sdkReader{ctx.KVStore(b.k.storeKey)}}
	if e := issuance.ConsumeMintAuthorization(w, p); e != nil {
		return e
	}
	n, e := b.SupplySat(ctx)
	if e != nil {
		return e
	}
	raw, _ := json.Marshal(n + p.AmountSat)
	return w.Put(testSupplyKey, raw)
}
func (b bankStub) SendCredit(ctx sdk.Context, p issuance.Plan) error {
	if b.failSend {
		return errors.New("injected send failure")
	}
	raw, _ := json.Marshal(p.AmountSat)
	ctx.KVStore(b.k.storeKey).Set([]byte("test/balance/"+p.Recipient), raw)
	return nil
}
func mineTx(parent wire.BlockHeader, tx *wire.MsgTx) wire.BlockHeader {
	h := mine(parent, 99)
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
func proof(tx *wire.MsgTx, h wire.BlockHeader, sender string) *types.MsgSubmitTxEvidence {
	var raw bytes.Buffer
	_ = tx.Serialize(&raw)
	id := h.BlockHash()
	gen := chaincfg.RegressionNetParams.GenesisHash
	return &types.MsgSubmitTxEvidence{Sender: sender, Network: "regtest", RuleVersion: 1, BitcoinGenesis: gen[:], BlockHash: id[:], RawTx: raw.Bytes()}
}
func creditFixture(t *testing.T) (sdk.Context, Keeper, []*types.MsgSubmitTxEvidence, *types.MsgCreditDeposit) {
	t.Helper()
	ctx, k, cfg := registryFixture(t, 100)
	req := requestAddress(t, ctx, k, cfg.Entries[0])
	if _, e := finalizeAddress(ctx, k, cfg, req.Address.RequestId, cfg.Entries[0]); e != nil {
		t.Fatal(e)
	}
	p, e := k.ModuleParams(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p.Evidence = types.DefaultEvidenceParams()
	p.Evidence.Enabled = true
	p.Issuance = types.DefaultIssuanceParams()
	p.Issuance.Enabled = true
	data, _ := json.Marshal(p)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, data)
	prev := wire.NewMsgTx(2)
	prev.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{77}}, nil, nil))
	prev.AddTxOut(wire.NewTxOut(2000, []byte{0x51}))
	dep := wire.NewMsgTx(2)
	dep.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: prev.TxHash()}, nil, nil))
	dep.AddTxOut(wire.NewTxOut(1000, cfg.Entries[0].Script))
	a := mineTx(chaincfg.RegressionNetParams.GenesisBlock.Header, prev)
	b := mineTx(a, dep)
	tip := mine(b, 101)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(a), raw(b), raw(tip)}); e != nil {
		t.Fatal(e)
	}
	sender := cfg.Entries[1].Recipient
	proofs := []*types.MsgSubmitTxEvidence{proof(prev, a, sender), proof(dep, b, sender)}
	gen := chaincfg.RegressionNetParams.GenesisHash
	ah, bh := a.BlockHash(), b.BlockHash()
	aid, bid := prev.TxHash(), dep.TxHash()
	msg := &types.MsgCreditDeposit{Sender: sender, TxRef: &types.TxEvidenceRef{BitcoinGenesis: gen[:], BlockHash: bh[:], Txid: bid[:]}, PrevoutRefs: []types.TxEvidenceRef{{BitcoinGenesis: gen[:], BlockHash: ah[:], Txid: aid[:]}}, RuleVersion: 1}
	k = k.WithIssuance(assetStub{}, bankStub{k: k})
	return ctx.WithBlockHeight(2), k, proofs, msg
}
func TestCreditExternalSDKAndReplay(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	ref, prevs, _ := msg.CoreRefs()
	preview, facts, _, err := k.ResolveClassificationFacts(ctx, ref, prevs)
	if err != nil || len(preview.Outputs) != 1 || !preview.Outputs[0].EligibleForCreditChecks {
		t.Fatalf("classification=%+v facts=%+v err=%v", preview, facts, err)
	}
	result, e := server.CreditDeposit(ctx, msg)
	if e != nil || result.AlreadyCredited || result.Credit.AmountSat != 1000 || result.Credit.Recipient == msg.Sender {
		t.Fatal(result, e)
	}
	before := len(ctx.EventManager().Events())
	again, e := server.CreditDeposit(ctx, msg)
	if e != nil || !again.AlreadyCredited || len(ctx.EventManager().Events()) != before {
		t.Fatal(again, e)
	}
	s, e := NewQueryServer(k).ReserveSummary(ctx, &types.QueryReserveSummaryRequest{})
	if e != nil || s.SupplySat != 1000 || s.ReserveSat != 1000 || s.UnissuedSat != 0 {
		t.Fatal(s, e)
	}
	if _, needs, e := k.ResolveAdmissionMaterial(ctx, []sdk.Msg{msg}); e != nil || len(needs) != 0 {
		t.Fatal(needs, e)
	}
}
func TestCreditProofDependenciesAndRollback(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	if e := k.ValidateCreditDependencyScope(ctx, []sdk.Msg{msg}); e == nil {
		t.Fatal("missing dependencies accepted")
	}
	all := []sdk.Msg{proofs[0], proofs[1], msg}
	if e := k.ValidateCreditDependencyScope(ctx, all); e != nil {
		t.Fatal(e)
	}
	if _, needs, e := k.ResolveAdmissionMaterial(ctx, all); e != nil || len(needs) != 2 {
		t.Fatal(needs, e)
	}
	outer, _ := ctx.CacheContext()
	server := NewMsgServerImpl(k.WithIssuance(assetStub{}, bankStub{k: k, failSend: true}))
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(outer, p); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := server.CreditDeposit(outer, msg); e == nil {
		t.Fatal("send failure ignored")
	}
	// The per-message cache rolls back supply even before discarding the outer tx.
	n, _ := (bankStub{k: k}).SupplySat(outer)
	if n != 0 {
		t.Fatal("mint survived send failure", n)
	}
	op := classification.Outpoint{Genesis: types.EvidenceConfig().Genesis, TxID: chainhash.Hash{}, Vout: 0}
	copy(op.TxID[:], msg.TxRef.Txid)
	if _, found, e := issuance.GetCredit(sdkReader{outer.KVStore(k.storeKey)}, op); e != nil || found {
		t.Fatal("partial marker", e)
	}
	parent, _ := k.ExportModuleGenesis(ctx)
	if len(parent.IssuanceSnapshot) != 0 {
		t.Fatal("discarded outer proofs leaked")
	}
}
func TestCreditKnownSpendAndLateSpend(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "known_before", true: "learned_after"}[late], func(t *testing.T) {
			ctx, k, proofs, msg := creditFixture(t)
			server := NewMsgServerImpl(k)
			for _, p := range proofs {
				if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
					t.Fatal(e)
				}
			}
			if late {
				if _, e := server.CreditDeposit(ctx, msg); e != nil {
					t.Fatal(e)
				}
			}
			tx := wire.NewMsgTx(2)
			var id chainhash.Hash
			copy(id[:], msg.TxRef.Txid)
			tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: id}, nil, nil))
			tx.AddTxOut(wire.NewTxOut(900, []byte{0x51}))
			h, e := k.chain(ctx, true)
			if e != nil {
				t.Fatal(e)
			}
			info, e := h.Header(h.Tip().Hash)
			if e != nil {
				t.Fatal(e)
			}
			var parent wire.BlockHeader
			_ = parent.Deserialize(bytes.NewReader(info.Raw))
			spendHeader := mineTx(parent, tx)
			tip := mine(spendHeader, 103)
			headerCtx := ctx.WithBlockHeight(3)
			if _, e = k.SubmitHeaders(headerCtx, [][]byte{raw(spendHeader), raw(tip)}); e != nil {
				t.Fatal(e)
			}
			spendCtx := ctx.WithBlockHeight(4)
			if _, e = server.SubmitTxEvidence(spendCtx, proof(tx, spendHeader, msg.Sender)); e != nil {
				t.Fatal(e)
			}
			// Replaying a still-canonical deposit proof cannot resurrect a known
			// spent source or start the orphan-recovery path.
			if _, e = server.SubmitTxEvidence(spendCtx, proofs[1]); e != nil {
				t.Fatal(e)
			}
			if !late {
				if _, e = server.CreditDeposit(spendCtx, msg); !errors.Is(e, types.ErrCreditUnavailable) {
					t.Fatal("spent credited", e)
				}
			}
			s, e := NewQueryServer(k).ReserveSummary(spendCtx, &types.QueryReserveSummaryRequest{})
			if e != nil {
				t.Fatal(e)
			}
			if s.ReserveSat != 0 || s.Reconciling {
				t.Fatal("known-spend proof replay restored reserve or reconciliation", s)
			}
			if late && (!s.Paused || s.SupplySat != 1000 || s.DeficitSat != 1000) {
				t.Fatal(s)
			}
		})
	}
}
