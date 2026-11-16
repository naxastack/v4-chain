package types

import (
	"bytes"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"testing"
)

func TestTSSAddressMessagesRejectInvalidDomains(t *testing.T) {
	owner := sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String()
	good := MsgConfigureTSSAddressPolicy{Authority: owner, WalletId: bytes.Repeat([]byte{1}, 32), RootId: bytes.Repeat([]byte{2}, 32), GenerationRule: 1, Enabled: true}
	if e := good.ValidateBasic(); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"authority", "wallet", "root", "rule", "branch", "limit", "version"} {
		m := good
		switch kind {
		case "authority":
			m.Authority = "bad"
		case "wallet":
			m.WalletId = make([]byte, 32)
		case "root":
			m.RootId = nil
		case "rule":
			m.GenerationRule = 2
		case "branch":
			m.Branch = 1
		case "limit":
			m.GenerationRule = 2
		case "version":
			m.ExpectedPolicyVersion = ^uint64(0)
		}
		if m.ValidateBasic() == nil {
			t.Fatal("invalid policy admitted", kind)
		}
	}
	goodFinalize := MsgFinalizeDerivedDepositAddress{Sender: owner, Recipient: owner, RequestId: 1}
	if e := goodFinalize.ValidateBasic(); e != nil {
		t.Fatal(e)
	}
	for _, m := range []MsgFinalizeDerivedDepositAddress{{Sender: owner, Recipient: owner}, {Sender: "bad", Recipient: owner, RequestId: 1}, {Sender: owner, Recipient: "bad", RequestId: 1}} {
		if m.ValidateBasic() == nil {
			t.Fatal("invalid finalizer admitted")
		}
	}
}
