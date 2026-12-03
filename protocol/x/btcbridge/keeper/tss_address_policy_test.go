package keeper

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"testing"
)

// Public-state unit fixture only. This is not a DKG or certificate-admission test.
func derivedAddressFixture(t *testing.T) (sdk.Context, Keeper, types.MsgConfigureTSSAddressPolicy) {
	t.Helper()
	ctx, k := fixture(t)
	ctx = ctx.WithChainID("naxa-derived-unit").WithHeaderHash(bytes.Repeat([]byte{9}, 32))
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	authority := sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String()
	k = k.WithTSSAuthority(authority)
	wallet, root := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	c := types.TSSCommittee{Version: 1, WalletId: wallet, RootId: root, Epoch: 1, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Active"}
	var public maintenance.PublicContext
	public.NetworkID = TSSNetworkID(ctx.ChainID(), c.BitcoinGenesis, wallet)
	copy(public.RootID[:], root)
	public.Epoch = 1
	public.Required = 2
	public.ChainCode[0] = 7
	point := func(n byte) (p [33]byte) {
		b := make([]byte, 32)
		b[31] = n
		s := curve.Secp256k1{}.NewScalar()
		if e := s.UnmarshalBinary(b); e != nil {
			t.Fatal(e)
		}
		raw, e := s.ActOnBase().MarshalBinary()
		if e != nil {
			t.Fatal(e)
		}
		copy(p[:], raw)
		return
	}
	public.RootPoint = point(1)
	for i, id := range []string{"A", "B", "C"} {
		auth := point(byte(i + 2))
		member := types.TSSMember{NodeId: id, Slot: uint32(i + 1), PeerId: "peer-" + id, IdentityPublic: bytes.Repeat([]byte{byte(i + 1)}, 32), DkgAuthPublic: auth[:], Addresses: []string{"/ip4/127.0.0.1/tcp/14001"}}
		c.Members = append(c.Members, member)
		n := manifest.Member{NodeID: id, Slot: uint16(i + 1), PeerID: member.PeerId, DKGAuthPublic: member.DkgAuthPublic, Addresses: member.Addresses}
		copy(n.IdentityPublic[:], member.IdentityPublic)
		public.Committee.Members = append(public.Committee.Members, n)
		public.Shares = append(public.Shares, adapter.PublicPoint{Slot: uint16(i + 1), Point: auth})
	}
	public.Committee.RequiredSigners = 2
	if _, e := maintenance.Digest(public); e != nil {
		t.Fatal(e)
	}
	raw, e := c.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	ctx.KVStore(k.storeKey).Set(tssCommitteeKey(false, wallet), raw)
	raw, e = json.Marshal(public)
	if e != nil {
		t.Fatal(e)
	}
	ctx.KVStore(k.storeKey).Set(publicContextKey(wallet), raw)
	return ctx, k, types.MsgConfigureTSSAddressPolicy{Authority: authority, WalletId: wallet, RootId: root, GenerationRule: 1, Enabled: true}
}
func TestTSSAddressPolicyAuthenticatesCommittedRoot(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	bad := m
	bad.Authority = sdk.AccAddress(bytes.Repeat([]byte{8}, 20)).String()
	if _, e := k.ConfigureTSSAddressPolicy(ctx, bad); e == nil {
		t.Fatal("ordinary account configured root")
	}
	if v, e := k.ConfigureTSSAddressPolicy(ctx, m); e != nil || v != 1 {
		t.Fatal(v, e)
	}
	if _, e := k.ConfigureTSSAddressPolicy(ctx, m); e == nil {
		t.Fatal("stale policy accepted")
	}
	q, e := NewQueryServer(k).TSSAddressPolicy(ctx, &types.QueryTSSAddressPolicyRequest{})
	if e != nil || !q.Configured || q.Policy.PolicyVersion != 1 || len(q.Policy.RootPoint) != 33 {
		t.Fatal(q, e)
	}
	// Current committee without its matching public context is insufficient.
	ctx.KVStore(k.storeKey).Delete(publicContextKey(m.WalletId))
	m.ExpectedPolicyVersion = 1
	if _, e = k.ConfigureTSSAddressPolicy(ctx, m); e == nil {
		t.Fatal("missing public context admitted")
	}
}
func TestTSSAddressPolicyRequiresRootBeforeLegacyMigration(t *testing.T) {
	ctx, _, m := derivedAddressFixture(t)
	// A separate legacy approved control must not silently disappear on upgrade.
	c := types.DefaultRegistryConfig(ctx.ChainID())
	c.ControlScripts = [][]byte{append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)}
	other, otherK := fixture(t)
	other = other.WithChainID(ctx.ChainID())
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Registry = &types.RegistryGenesis{Config: c}
	if e := otherK.InitModuleGenesis(other, *g); e != nil {
		t.Fatal(e)
	}
	otherK = otherK.WithTSSAuthority(m.Authority)
	if _, e := otherK.ConfigureTSSAddressPolicy(other, m); e == nil {
		t.Fatal("legacy controls lost", e)
	}
}
func TestTSSDerivedRequestUsesOneSDKTransaction(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, m); e != nil {
		t.Fatal(e)
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(h)}); e != nil {
		t.Fatal(e)
	}
	sender := sdk.AccAddress(bytes.Repeat([]byte{4}, 20)).String()
	accounts := &depositAddressAccounts{}
	server := NewMsgServerImpl(k.WithBusinessSubaccounts(accounts))
	request := &types.MsgRequestDepositAddress{Sender: sender, Network: "regtest", RuleVersion: 1}
	outer, _ := ctx.CacheContext()
	r, e := server.RequestDepositAddress(outer, request)
	if e != nil || r.Address.Status != "Registered" || len(r.Address.Script) != 34 || r.Address.RegistryFormat != 2 {
		t.Fatal(r, e)
	}
	q, e := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: sender})
	if e != nil || q.Address.Status != "NotRequested" {
		t.Fatal("escaped outer transaction", q, e)
	}
	accounts.perpError = types.ErrDisabled
	if _, e = server.RequestDepositAddress(ctx, request); e != types.ErrDisabled {
		t.Fatal("expected injected account error", e)
	}
	q, e = NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: sender})
	if e != nil || q.Address.Status != "NotRequested" {
		t.Fatal("address escaped account failure", q, e)
	}
	accounts.perpError = nil
	r, e = server.RequestDepositAddress(ctx, request)
	if e != nil {
		t.Fatal(e)
	}
	again, e := server.RequestDepositAddress(ctx, request)
	if e != nil || !bytes.Equal(r.Address.Script, again.Address.Script) || again.Created || again.Address.AllocationIndex != 0 {
		t.Fatal(again, e)
	}
	q, e = NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: sender})
	if e != nil || !bytes.Equal(q.Address.Script, r.Address.Script) {
		t.Fatal(q, e)
	}
	root, e := k.LoadActiveAddressRoot(ctx, m.WalletId, m.RootId)
	if e != nil {
		t.Fatal(e)
	}
	b, e := registry.GetDerived(newSDKStore(ctx, k.storeKey, true), sdk.MustAccAddressFromBech32(sender))
	if e != nil || b.InitialKeyEpoch != root.Epoch {
		t.Fatal(e)
	}
}

func TestTSSDerivedPendingThirdPartyFinalizeAndMaintenance(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, m); e != nil {
		t.Fatal(e)
	}
	alice := sdk.AccAddress(bytes.Repeat([]byte{4}, 20)).String()
	payer := sdk.AccAddress(bytes.Repeat([]byte{5}, 20)).String()
	server := NewMsgServerImpl(k)
	req, e := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: alice, Network: "regtest", RuleVersion: 1})
	if e != nil || req.Address.Status != "Requested" || len(req.Address.Script) != 0 {
		t.Fatal(req, e)
	}
	finalize := &types.MsgFinalizeDerivedDepositAddress{Sender: payer, Recipient: alice, RequestId: req.Address.RequestId}
	if _, e = server.FinalizeDerivedDepositAddress(ctx, finalize); e == nil {
		t.Fatal("unready checkpoint accepted")
	}
	c, _, _ := k.CurrentTSSCommittee(ctx, m.WalletId)
	pending := c
	pending.Status = "Candidate"
	pending.Version++
	pending.Epoch++
	b, _ := pending.Marshal()
	ctx.KVStore(k.storeKey).Set(tssCommitteeKey(true, m.WalletId), b)
	if _, e = server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: payer, Network: "regtest", RuleVersion: 1}); e == nil {
		t.Fatal("allocation during maintenance admitted")
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(h)}); e != nil {
		t.Fatal(e)
	}
	if _, e = server.FinalizeDerivedDepositAddress(ctx, finalize); e == nil {
		t.Fatal("finalization during maintenance admitted")
	}
	// Simulate the committed post-maintenance public state; real certificates are
	// exercised separately by the admitted T01 suite and later live T02 matrix.
	c.Epoch++
	c.Version++
	b, _ = c.Marshal()
	ctx.KVStore(k.storeKey).Set(tssCommitteeKey(false, m.WalletId), b)
	ctx.KVStore(k.storeKey).Delete(tssCommitteeKey(true, m.WalletId))
	var public maintenance.PublicContext
	if e = json.Unmarshal(ctx.KVStore(k.storeKey).Get(publicContextKey(m.WalletId)), &public); e != nil {
		t.Fatal(e)
	}
	public.Epoch++
	b, _ = json.Marshal(public)
	ctx.KVStore(k.storeKey).Set(publicContextKey(m.WalletId), b)
	wrong := *finalize
	wrong.Recipient = payer
	if _, e = server.FinalizeDerivedDepositAddress(ctx, &wrong); e == nil {
		t.Fatal("payer changed recipient")
	}
	result, e := server.FinalizeDerivedDepositAddress(ctx, finalize)
	if e != nil || !result.Created || result.Address.InitialKeyEpoch != 1 || result.Address.Status != "Registered" {
		t.Fatal(result, e)
	}
	duplicate, e := server.FinalizeDerivedDepositAddress(ctx, finalize)
	if e != nil || duplicate.Created || !bytes.Equal(duplicate.Address.Script, result.Address.Script) {
		t.Fatal(duplicate, e)
	}
	lookup, e := NewQueryServer(k).LookupScript(ctx, &types.QueryLookupScriptRequest{Script: result.Address.Script})
	if e != nil || lookup.Address.Recipient != alice {
		t.Fatal(lookup, e)
	}
	fork1 := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 11)
	fork2 := mine(fork1, 12)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(fork1), raw(fork2)}); e != nil {
		t.Fatal(e)
	}
	q, e := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	if e != nil || q.Address.Status != "Registered" {
		t.Fatal("reorg changed derived registration", q, e)
	}
	b1 := mine(h, 2)
	b2 := mine(b1, 3)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(b1), raw(b2)}); e != nil {
		t.Fatal(e)
	}
	q, e = NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: alice})
	if e != nil || q.Address.Status != "Registered" {
		t.Fatal("restored fork changed permanent address", q, e)
	}
}
func verifyDerivedAddressGenesisRoundTrip(t *testing.T, tss *types.TSSGenesis, chain, authority string, wallet, root []byte) {
	t.Helper()
	ctx, k := fixture(t)
	ctx = ctx.WithChainID(chain).WithHeaderHash(bytes.Repeat([]byte{8}, 32))
	k = k.WithTSSAuthority(authority)
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Tss = tss
	legacyOwner := sdk.AccAddress(bytes.Repeat([]byte{8}, 20)).String()
	cfg := types.DefaultRegistryConfig(chain)
	cfg.Enabled = true
	cfg.Generators = []string{authority}
	entry := types.ApprovedAddress{Recipient: legacyOwner, Script: append([]byte{0, 20}, bytes.Repeat([]byte{3}, 20)...), CustodyKeyId: "legacy-test", DerivationReference: "legacy-path", GenerationReference: "legacy-proof", KeyEpoch: 1, RuleVersion: 1}
	cfg.Entries = []types.ApprovedAddress{entry}
	cfg.ControlScripts = [][]byte{entry.Script}
	g.Registry = &types.RegistryGenesis{Config: cfg}
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	old, e := NewMsgServerImpl(k).RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: legacyOwner, Network: "regtest", RuleVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e := k.ConfigureTSSAddressPolicy(ctx, types.MsgConfigureTSSAddressPolicy{Authority: authority, WalletId: wallet, RootId: root, GenerationRule: 1, Enabled: true}); e != nil {
		t.Fatal(e)
	}
	owner := sdk.AccAddress(bytes.Repeat([]byte{4}, 20)).String()
	server := NewMsgServerImpl(k)
	req, e := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: owner, Network: "regtest", RuleVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(h)}); e != nil {
		t.Fatal(e)
	}
	if _, e = server.FinalizeDerivedDepositAddress(ctx, &types.MsgFinalizeDerivedDepositAddress{Sender: authority, Recipient: owner, RequestId: req.Address.RequestId}); e != nil {
		t.Fatal(e)
	}
	if _, e = server.FinalizeDepositAddress(ctx, &types.MsgFinalizeDepositAddress{Sender: authority, Network: "regtest", RuleVersion: 1, RequestId: old.Address.RequestId, Evidence: entry}); e != nil {
		t.Fatal(e)
	}
	exported, e := k.ExportModuleGenesis(ctx)
	if e != nil || len(exported.Registry.DerivedSnapshot) == 0 {
		t.Fatal("derived state lost", e)
	}
	restoreCtx, restored := fixture(t)
	restoreCtx = restoreCtx.WithChainID(chain)
	if e = restored.InitModuleGenesis(restoreCtx, *exported); e != nil {
		t.Fatal(e)
	}
	restoredOld, e := NewQueryServer(restored).DepositAddress(restoreCtx, &types.QueryDepositAddressRequest{Recipient: legacyOwner})
	if e != nil || restoredOld.Address.RegistrationId != 1 || !bytes.Equal(restoredOld.Address.Script, entry.Script) {
		t.Fatal(restoredOld, e)
	}
	before, e := NewQueryServer(k).DepositAddress(ctx, &types.QueryDepositAddressRequest{Recipient: owner})
	if e != nil {
		t.Fatal(e)
	}
	after, e := NewQueryServer(restored).DepositAddress(restoreCtx, &types.QueryDepositAddressRequest{Recipient: owner})
	if e != nil || !bytes.Equal(before.Address.Script, after.Address.Script) || after.Address.RegistrationId != before.Address.RegistrationId {
		t.Fatal(after, e)
	}
	bad := *exported
	registryCopy := *exported.Registry
	bad.Registry = &registryCopy
	bad.Registry.DerivedSnapshot = append([]byte(nil), bad.Registry.DerivedSnapshot...)
	bad.Registry.DerivedSnapshot[len(bad.Registry.DerivedSnapshot)-1] ^= 1
	badCtx, badK := fixture(t)
	badCtx = badCtx.WithChainID(chain)
	if e = badK.InitModuleGenesis(badCtx, bad); e == nil {
		t.Fatal("corrupt derived snapshot accepted")
	}
	if _, e = badK.Status(badCtx); e != ErrUninitialized {
		t.Fatal("failed import left partial module", e)
	}
}

type inconsistentPublicAddressDeriver struct{}

func (inconsistentPublicAddressDeriver) Derive(root registry.AddressRoot, path []uint32) ([]byte, error) {
	script, e := (TSSPublicAddressDeriver{}).Derive(root, path)
	if e != nil {
		return nil, e
	}
	script[len(script)-1] ^= 1
	return script, nil
}
func TestDerivedGenesisRejectsConsistentButWrongPublicScript(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	root, e := k.LoadActiveAddressRoot(ctx, m.WalletId, m.RootId)
	if e != nil {
		t.Fatal(e)
	}
	db, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p := registry.AddressPolicy{Format: 2, ChainID: ctx.ChainID(), Network: "regtest", Genesis: chaincfg.RegressionNetParams.GenesisHash[:], Root: root, GenerationRule: 1, Enabled: true}
	if e = registry.ConfigureAddressPolicy(db, p, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = registry.RequestDerived(db, ctx.ChainID(), []byte{4}, blockPosition(ctx), root, inconsistentPublicAddressDeriver{}); e != nil {
		t.Fatal(e)
	}
	snapshot, e := registry.ExportDerivedState(db)
	if e != nil {
		t.Fatal(e)
	} // Structurally self-consistent; cryptographically wrong.
	if e = k.initDerivedAddressGenesis(ctx, &types.RegistryGenesis{DerivedSnapshot: snapshot}); e == nil {
		t.Fatal("incorrect public-root script accepted")
	}
	configured, e := registry.HasAddressPolicy(newSDKStore(ctx, k.storeKey, true))
	if e != nil || configured {
		t.Fatal("failed public validation left partial derived state", configured, e)
	}
}

func TestActiveAddressRootRejectsMismatchedPublicState(t *testing.T) {
	for _, kind := range []string{"root", "network", "committee", "epoch", "shares", "pending"} {
		t.Run(kind, func(t *testing.T) {
			ctx, k, m := derivedAddressFixture(t)
			var public maintenance.PublicContext
			if e := json.Unmarshal(ctx.KVStore(k.storeKey).Get(publicContextKey(m.WalletId)), &public); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "root":
				m.RootId = bytes.Repeat([]byte{8}, 32)
			case "network":
				ctx = ctx.WithChainID(ctx.ChainID() + "-foreign")
			case "epoch":
				public.Epoch++
			case "shares":
				public.Shares[0].Point = public.RootPoint
			case "committee", "pending":
				c, _, e := k.CurrentTSSCommittee(ctx, m.WalletId)
				if e != nil {
					t.Fatal(e)
				}
				pending := kind == "pending"
				if pending {
					c.Status = "Candidate"
					c.Version++
					c.Epoch++
				} else {
					c.Members[0].NodeId = "X"
				}
				raw, e := c.Marshal()
				if e != nil {
					t.Fatal(e)
				}
				ctx.KVStore(k.storeKey).Set(tssCommitteeKey(pending, m.WalletId), raw)
			}
			raw, e := json.Marshal(public)
			if e != nil {
				t.Fatal(e)
			}
			ctx.KVStore(k.storeKey).Set(publicContextKey(m.WalletId), raw)
			if _, e = k.LoadActiveAddressRoot(ctx, m.WalletId, m.RootId); e == nil {
				t.Fatal("inconsistent active root accepted", kind)
			}
		})
	}
}
