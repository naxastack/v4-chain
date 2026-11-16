package keeper

import (
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestTSSProposalMessageRejectsNilAndUnconfiguredAuthority(t *testing.T) {
	ctx, k := fixture(t)
	s := NewMsgServerImpl(k)
	if _, e := s.ProposeTSSConfig(ctx, nil); e == nil {
		t.Fatal("nil proposal accepted")
	}
	if _, e := s.ProposeTSSConfig(ctx, &types.MsgProposeTSSConfig{Authority: "untrusted"}); e == nil {
		t.Fatal("missing authority accepted")
	}
}
