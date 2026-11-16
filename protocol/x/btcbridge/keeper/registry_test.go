package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
	"time"
)

func registryFixture(t *testing.T, cap uint32) (sdk.Context, Keeper, types.RegistryConfig) {
	t.Helper()
	ctx, k := fixture(t)
	ctx = ctx.WithChainID("naxa-test").WithHeaderHash(bytes.Repeat([]byte{7}, 32))
	gen := chaincfg.RegressionNetParams.GenesisHash
	a := sdk.AccAddress(bytes.Repeat([]byte{11}, 20)).String()
	b := sdk.AccAddress(bytes.Repeat([]byte{12}, 20)).String()
	cfg := types.RegistryConfig{Enabled: true, NaxaChainId: ctx.ChainID(), Network: "regtest", BitcoinGenesis: gen[:], ScanAnchor: types.HeaderTip{Hash: gen[:]}, Generators: []string{a}, MaxAddresses: 100}
	for i, owner := range []string{a, b} {
		cfg.Entries = append(cfg.Entries, types.ApprovedAddress{Recipient: owner, Script: append([]byte{0, 20}, bytes.Repeat([]byte{byte(i + 1)}, 20)...), CustodyKeyId: "test-root", DerivationReference: []string{"path-alice", "path-bob"}[i], GenerationReference: []string{"proof-alice", "proof-bob"}[i], KeyEpoch: 1, RuleVersion: 1})
		cfg.ControlScripts = append(cfg.ControlScripts, cfg.Entries[i].Script)
	}
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Params.MaxRecords = cap
	g.Registry = &types.RegistryGenesis{Config: cfg}
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	return ctx, k, cfg
}
func requestAddress(t *testing.T, ctx sdk.Context, k Keeper, entry types.ApprovedAddress) *types.MsgRequestDepositAddressResponse {
	t.Helper()
	r, e := NewMsgServerImpl(k).RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: entry.Recipient, Network: "regtest", RuleVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func finalizeAddress(ctx sdk.Context, k Keeper, c types.RegistryConfig, id uint64, e types.ApprovedAddress) (*types.MsgFinalizeDepositAddressResponse, error) {
	return NewMsgServerImpl(k).FinalizeDepositAddress(ctx, &types.MsgFinalizeDepositAddress{Sender: c.Generators[0], Network: "regtest", RuleVersion: 1, RequestId: id, Evidence: e})
}
func TestRegistryRealTipRetryAndDispute(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	req := requestAddress(t, ctx, k, c.Entries[0])
	if len(req.Address.Script) != 0 || req.Address.Status != "Requested" {
		t.Fatal("candidate exposed")
	}
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 11)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(a)}); e != nil {
		t.Fatal(e)
	}
	r, e := finalizeAddress(ctx, k, c, req.Address.RequestId, c.Entries[0])
	actualHash := chaincfg.RegressionNetParams.GenesisBlock.BlockHash()
	if e != nil || !r.Created || !bytes.Equal(r.Address.ScanStartBlock.Hash, actualHash[:]) || r.Address.IssuanceReady {
		t.Fatal("not the selected scan-start block", e)
	}
	b := mine(a, 12)
	k.SubmitHeaders(ctx, [][]byte{raw(b)})
	before := len(ctx.EventManager().Events())
	retry, e := finalizeAddress(ctx, k, c, req.Address.RequestId, c.Entries[0])
	if e != nil || retry.Created || retry.Address.RegistryVersion != 1 || !bytes.Equal(r.Address.ScanStartBlock.Hash, retry.Address.ScanStartBlock.Hash) || len(ctx.EventManager().Events()) != before {
		t.Fatal("retry mutated binding", e)
	}
	fork1 := mine(g, 21)
	fork2 := mine(fork1, 22)
	fork3 := mine(fork2, 23)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2), raw(fork3)}); e != nil {
		t.Fatal(e)
	}
	q, e := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient, Network: "regtest"})
	if e != nil || q.Address.Status != "Registered" {
		t.Fatal("reorg changed permanent address", e)
	}
	b3 := mine(b, 13)
	b4 := mine(b3, 14)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(b3), raw(b4)}); e != nil {
		t.Fatal(e)
	}
	q, _ = NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
	if q.Address.Status != "Registered" {
		t.Fatal("restored fork changed registration")
	}
	exported, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	other, k2 := fixture(t)
	other = other.WithChainID(ctx.ChainID())
	if e = k2.InitModuleGenesis(other, *exported); e != nil {
		t.Fatal(e)
	}
	q, e = NewQueryServer(k2).DepositAddress(other, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
	if e != nil || q.Address.Status != "Registered" {
		t.Fatal("genesis lost registration", e)
	}
}
func TestRegistrySDKAtomicityAndRecovery(t *testing.T) {
	ctx, k, c := registryFixture(t, 2)
	a := requestAddress(t, ctx, k, c.Entries[0])
	tx, _ := ctx.CacheContext()
	if _, e := finalizeAddress(tx, k, c, a.Address.RequestId, c.Entries[0]); e != nil {
		t.Fatal(e)
	}
	q, _ := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
	if q.Address.Status != "Requested" {
		t.Fatal("discarded finalize leaked")
	}
	r, e := finalizeAddress(ctx, k, c, a.Address.RequestId, c.Entries[0])
	if e != nil {
		t.Fatal(e)
	}
	requestAddress(t, ctx, k, c.Entries[1])
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	h := mine(g, 1)
	k.SubmitHeaders(ctx, [][]byte{raw(h)})
	hh := mine(h, 2)
	result, e := k.SubmitHeaders(ctx, [][]byte{raw(hh)})
	if e != nil || !result.RecoveryRequired {
		t.Fatal(e)
	}
	if _, e = finalizeAddress(ctx, k, c, 2, c.Entries[1]); e == nil {
		t.Fatal("paused new finalize accepted")
	}
	retry, e := finalizeAddress(ctx, k, c, r.Address.RequestId, c.Entries[0])
	if e != nil || retry.Created || retry.Address.HeadReady {
		t.Fatal("paused retry failed or bypassed safety", e)
	}
	limited := ctx.WithGasMeter(storetypes.NewGasMeter(1))
	func() {
		defer func() {
			if recover() == nil {
				t.Error("gas exhaustion missing")
			}
		}()
		NewMsgServerImpl(k).RequestDepositAddress(limited, &types.MsgRequestDepositAddress{Sender: c.Entries[0].Recipient, Network: "regtest", RuleVersion: 1})
	}()
	q, _ = NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
	if q.Address.RegistryVersion != 1 {
		t.Fatal("gas failure changed state")
	}
}
func TestRegistryRejectsEvidenceAndDomain(t *testing.T) {
	for _, kind := range []string{"signer", "network", "rule", "script", "key", "path", "proof", "owner", "epoch"} {
		t.Run(kind, func(t *testing.T) {
			ctx, k, c := registryFixture(t, 100)
			r := requestAddress(t, ctx, k, c.Entries[0])
			m := &types.MsgFinalizeDepositAddress{Sender: c.Generators[0], Network: "regtest", RuleVersion: 1, RequestId: r.Address.RequestId, Evidence: c.Entries[0]}
			switch kind {
			case "signer":
				m.Sender = c.Entries[1].Recipient
			case "network":
				m.Network = "mainnet"
			case "rule":
				m.RuleVersion++
			case "script":
				m.Evidence.Script = c.Entries[1].Script
			case "key":
				m.Evidence.CustodyKeyId = "other"
			case "path":
				m.Evidence.DerivationReference = "other"
			case "proof":
				m.Evidence.GenerationReference = "other"
			case "owner":
				m.Evidence.Recipient = c.Entries[1].Recipient
			case "epoch":
				m.Evidence.KeyEpoch++
			}
			events := len(ctx.EventManager().Events())
			if _, e := NewMsgServerImpl(k).FinalizeDepositAddress(ctx, m); e == nil {
				t.Fatal("bad evidence accepted")
			} else if (kind == "key" || kind == "path" || kind == "proof") && !errors.Is(e, types.ErrGenerationEvidence) {
				t.Fatalf("fresh invalid evidence must use the evidence error, got %v", e)
			}
			q, e := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: c.Entries[0].Recipient})
			if e != nil || q.Address.Status != "Requested" || q.Address.RegistryVersion != 0 || len(ctx.EventManager().Events()) != events {
				t.Fatal("failed mutation", e)
			}
		})
	}
}

var _ = time.Second
