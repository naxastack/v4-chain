package keeper

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"testing"
)

// This is a public certificate/keeper unit fixture, NOT a real DKG ceremony.
// Each random identity signs independently; no wallet secret is reconstructed.
func TestTSSAuthorizedCertificateActivatesExactlyOnce(t *testing.T) {
	ctx, k := fixture(t)
	ctx = ctx.WithChainID("naxa-tss-unit")
	authority := sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String()
	k = k.WithTSSAuthority(authority).WithTSSTaskVerifier(VerifyTSSManifest)
	c := types.TSSCommittee{Version: 1, WalletId: bytes.Repeat([]byte{3}, 32), BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	m := manifest.Manifest{Version: 1, NetworkID: TSSNetworkID(ctx.ChainID(), c.BitcoinGenesis, c.WalletId), SessionID: [32]byte{9}, Operation: manifest.DKG, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	keys := make(map[uint16]crypto.PrivKey)
	var auth []dkg.AuthDescriptor
	var public adapter.PublicResult
	for i := 1; i <= 3; i++ {
		key, pub, e := crypto.GenerateEd25519Key(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		identity, e := pub.Raw()
		if e != nil {
			t.Fatal(e)
		}
		pid, e := peer.IDFromPublicKey(pub)
		if e != nil {
			t.Fatal(e)
		}
		_, secp, e := crypto.GenerateSecp256k1Key(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		authRaw, e := secp.Raw()
		if e != nil {
			t.Fatal(e)
		}
		n := manifest.Member{NodeID: fmt.Sprintf("N%d", i), Slot: uint16(i), PeerID: pid.String(), DKGAuthPublic: authRaw, Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 14000+i)}}
		copy(n.IdentityPublic[:], identity)
		m.Next.Members = append(m.Next.Members, n)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: n.Slot, NodeID: n.NodeID, NextSlot: n.Slot, NewReceiver: true})
		keys[n.Slot] = key
		var p [33]byte
		copy(p[:], authRaw)
		a, e := dkg.SignAuth(m.NetworkID, n.NodeID, n.PeerID, n.IdentityPublic, p, key)
		if e != nil {
			t.Fatal(e)
		}
		auth = append(auth, a)
		public.VerificationShares = append(public.VerificationShares, adapter.PublicPoint{Slot: n.Slot, Point: p})
		c.Members = append(c.Members, types.TSSMember{NodeId: n.NodeID, Slot: uint32(n.Slot), PeerId: n.PeerID, IdentityPublic: identity, DkgAuthPublic: authRaw, Addresses: n.Addresses, DkgAuthSignature: append([]byte(nil), a.Signature[:]...)})
	}
	// Synthetic PUBLIC polynomial points (1+x)G, never wallet entropy or a DKG claim.
	for i := 0; i <= 3; i++ {
		b := make([]byte, 32)
		b[31] = byte(i + 1)
		s := curve.Secp256k1{}.NewScalar()
		if e := s.UnmarshalBinary(b); e != nil {
			t.Fatal(e)
		}
		raw, e := s.ActOnBase().MarshalBinary()
		if e != nil {
			t.Fatal(e)
		}
		var p [33]byte
		copy(p[:], raw)
		if i == 0 {
			public.RootPoint = p
		} else {
			public.VerificationShares[i-1].Point = p
		}
	}
	m.Next.RequiredSigners = 2
	public.ChainCode[0] = 1
	public.CommitmentDigest[0] = 1
	root, e := dkg.NewPublicRoot(m, auth, public)
	if e != nil {
		t.Fatal(e)
	}
	payload, e := dkg.PreparePayload(root)
	if e != nil {
		t.Fatal(e)
	}
	cert := dkg.ActivationCertificate{Manifest: m, Auth: auth, Root: root}
	for slot := uint16(1); slot <= 3; slot++ {
		f, e := wire.NewFrame(m, wire.Data, slot, 0, dkg.PreparedPhase, 1, payload, keys[slot])
		if e != nil {
			t.Fatal(e)
		}
		cert.Prepared = append(cert.Prepared, f)
	}
	raw, e := cert.Canonical()
	if e != nil {
		t.Fatal(e)
	}
	if e = k.ProposeTSSConfig(ctx, types.MsgProposeTSSConfig{Authority: authority, Committee: &c}); e != nil {
		t.Fatal(e)
	}
	mf, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: bytes.Repeat([]byte{7}, 32), Attempt: 1, SessionId: m.SessionID[:], WalletId: c.WalletId, Operation: "DKG", Next: &c, Manifest: mf, ValidFromHeight: 1, ValidUntilHeight: 100}
	copyRaw, e := c.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	var unauthenticated types.TSSCommittee
	if e = unauthenticated.Unmarshal(copyRaw); e != nil {
		t.Fatal(e)
	}
	unauthenticated.Members[0].DkgAuthSignature = nil
	badTask := task
	badTask.Next = &unauthenticated
	if VerifyTSSManifest(ctx.ChainID(), badTask) == nil {
		t.Fatal("missing DKG authentication proof accepted")
	}
	if VerifyTSSManifest(ctx.ChainID()+"-other", task) == nil {
		t.Fatal("cross-chain authorization accepted")
	}
	unsupported := task
	unsupported.Operation = "Sign"
	if VerifyTSSManifest(ctx.ChainID(), unsupported) == nil {
		t.Fatal("withdrawal signing authorization accepted")
	}
	stale := task
	stale.OldVersion = 1
	if VerifyTSSManifest(ctx.ChainID(), stale) == nil {
		t.Fatal("stale configuration accepted")
	}
	if e = k.AuthorizeTSSCeremony(ctx.WithBlockHeight(101), types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task}); e == nil {
		t.Fatal("expired authorization accepted")
	}
	wrongAuthority := sdk.AccAddress(bytes.Repeat([]byte{2}, 20)).String()
	if e = k.AuthorizeTSSCeremony(ctx, types.MsgAuthorizeTSSCeremony{Authority: wrongAuthority, Task: &task}); e == nil {
		t.Fatal("ordinary account authorized ceremony")
	}
	if e = k.AuthorizeTSSCeremony(ctx, types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task}); e != nil {
		t.Fatal(e)
	}
	if e = k.AuthorizeTSSCeremony(ctx, types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task}); e == nil {
		t.Fatal("task/session replay authorized")
	}
	request := types.MsgSubmitTSSActivation{Sender: authority, TaskId: task.TaskId, Certificate: raw}
	cancelled, _ := ctx.CacheContext()
	cancelReq := types.MsgCancelTSSCeremony{Authority: authority, TaskId: task.TaskId}
	if _, e = k.CancelTSSCeremony(cancelled, types.MsgCancelTSSCeremony{Authority: wrongAuthority, TaskId: task.TaskId}); e == nil {
		t.Fatal("ordinary account cancelled ceremony")
	}
	if duplicate, e := k.CancelTSSCeremony(cancelled, cancelReq); e != nil || duplicate {
		t.Fatal(duplicate, e)
	}
	if duplicate, e := k.CancelTSSCeremony(cancelled, cancelReq); e != nil || !duplicate {
		t.Fatal(duplicate, e)
	}
	if _, e := k.SubmitTSSActivation(cancelled, request); e == nil {
		t.Fatal("cancelled task activated")
	}
	recovery := types.MsgAuthorizeTSSRecovery{Authority: authority, TaskId: task.TaskId, OriginalCertificate: raw, ValidFromHeight: 1, ValidUntilHeight: 200}
	badRecovery := recovery
	badRecovery.OriginalCertificate = []byte{1}
	if e = k.AuthorizeTSSRecovery(cancelled, badRecovery); e == nil {
		t.Fatal("invalid recovery result accepted")
	}
	badRecovery = recovery
	badRecovery.Authority = wrongAuthority
	if e = k.AuthorizeTSSRecovery(cancelled, badRecovery); e == nil {
		t.Fatal("ordinary account authorized recovery")
	}
	badRecovery = recovery
	badRecovery.ValidUntilHeight = 0
	if e = k.AuthorizeTSSRecovery(cancelled, badRecovery); e == nil {
		t.Fatal("invalid recovery window accepted")
	}
	if e = k.AuthorizeTSSRecovery(cancelled, recovery); e != nil {
		t.Fatal(e)
	}
	if duplicate, e := k.SubmitTSSActivation(cancelled, request); e != nil || duplicate {
		t.Fatal(duplicate, e)
	}
	recoveryExport, e := k.exportTSSGenesis(cancelled)
	if e != nil {
		t.Fatal(e)
	}
	rc, rk := fixture(t)
	rc = rc.WithChainID(ctx.ChainID())
	if e = rk.initTSSGenesis(rc, recoveryExport); e != nil {
		t.Fatal("recovery snapshot failed", e)
	}
	if duplicate, e := k.SubmitTSSActivation(ctx, request); e != nil || duplicate {
		t.Fatal(duplicate, e)
	}
	active, ok, e := k.CurrentTSSCommittee(ctx, c.WalletId)
	if e != nil || !ok || active.Status != "Active" || active.Epoch != 1 || !bytes.Equal(active.RootId, root.RootID[:]) {
		t.Fatal(active, ok, e)
	}
	if duplicate, e := k.SubmitTSSActivation(ctx, request); e != nil || !duplicate {
		t.Fatal(duplicate, e)
	}
	request.Certificate = append([]byte(nil), raw...)
	request.Certificate[len(raw)-1] ^= 1
	if _, e = k.SubmitTSSActivation(ctx, request); e == nil {
		t.Fatal("conflicting certificate accepted")
	}
	genesis, e := k.exportTSSGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	restoredCtx, restored := fixture(t)
	restoredCtx = restoredCtx.WithChainID(ctx.ChainID())
	if e = restored.initTSSGenesis(restoredCtx, genesis); e != nil {
		t.Fatal(e)
	}
	exported, e := restored.exportTSSGenesis(restoredCtx)
	if e != nil || !bytes.Equal(exported.PublicSnapshot, genesis.PublicSnapshot) {
		t.Fatal("restore changed public state", e)
	}
	var snapshot tssPublicSnapshot
	if e = json.Unmarshal(genesis.PublicSnapshot, &snapshot); e != nil {
		t.Fatal(e)
	}
	for i, row := range snapshot.Rows {
		if !bytes.HasPrefix(row.Key, []byte("btc/tss/v1/current/")) {
			continue
		}
		var altered types.TSSCommittee
		if e = altered.Unmarshal(row.Value); e != nil {
			t.Fatal(e)
		}
		altered.RequiredSigners = 3
		bad, e := altered.Marshal()
		if e != nil {
			t.Fatal(e)
		}
		snapshot.Rows[i].Value = bad
	}
	badRaw, e := json.Marshal(snapshot)
	if e != nil {
		t.Fatal(e)
	}
	badCtx, badKeeper := fixture(t)
	badCtx = badCtx.WithChainID(ctx.ChainID())
	if e = badKeeper.initTSSGenesis(badCtx, &types.TSSGenesis{PublicSnapshot: badRaw}); e == nil {
		t.Fatal("tampered snapshot accepted")
	}
	if _, found, e := badKeeper.CurrentTSSCommittee(badCtx, c.WalletId); e != nil || found {
		t.Fatal("failed restore left partial state", found, e)
	}
	verifyDerivedAddressGenesisRoundTrip(t, genesis, ctx.ChainID(), authority, active.WalletId, active.RootId)
}
