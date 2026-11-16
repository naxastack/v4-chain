package keeper

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestTSSCandidateRequiresAuthorityAndDoesNotActivate(t *testing.T) {
	ctx, k := fixture(t)
	authority := sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String()
	other := sdk.AccAddress(bytes.Repeat([]byte{2}, 20)).String()
	k = k.WithTSSAuthority(authority)
	c := types.TSSCommittee{Version: 1, WalletId: bytes.Repeat([]byte{1}, 32), BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	for i, id := range []string{"A", "B", "C"} {
		c.Members = append(c.Members, types.TSSMember{NodeId: id, Slot: uint32(i + 1), PeerId: "peer-" + id, IdentityPublic: bytes.Repeat([]byte{byte(i + 1)}, 32), DkgAuthPublic: append([]byte{2}, bytes.Repeat([]byte{byte(i + 1)}, 32)...), Addresses: []string{"/ip4/127.0.0.1/tcp/10001"}})
	}
	req := types.MsgProposeTSSConfig{Authority: other, Committee: &c}
	if k.ProposeTSSConfig(ctx, req) == nil {
		t.Fatal("ordinary account authorized")
	}
	req.Authority = authority
	if e := k.ProposeTSSConfig(ctx, req); e != nil {
		t.Fatal(e)
	}
	if _, ok, e := k.CurrentTSSCommittee(ctx, c.WalletId); e != nil || ok {
		t.Fatal("candidate activated", ok, e)
	}
	candidate, ok, e := k.PendingTSSCommittee(ctx, c.WalletId)
	if e != nil || !ok || candidate.Version != 1 {
		t.Fatal(candidate, ok, e)
	}
	if k.ProposeTSSConfig(ctx, req) == nil {
		t.Fatal("pending overwritten")
	}
}
