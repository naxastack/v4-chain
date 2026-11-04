package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestDepositBundleBoundariesAndOrder(t *testing.T) {
	g := types.EvidenceConfig().Genesis
	sender := sdk.AccAddress(bytes.Repeat([]byte{8}, 20)).String()
	b := depositBundle{Version: 1, Network: "regtest", Credits: []types.MsgCreditDeposit{{TxRef: &types.TxEvidenceRef{BitcoinGenesis: g[:], BlockHash: make([]byte, 32), Txid: make([]byte, 32)}, RuleVersion: 1}}}
	raw, _ := json.Marshal(b)
	msgs, e := buildDepositMessages(bytes.NewReader(raw), sender)
	if e != nil || len(msgs) != 1 || msgs[0].(*types.MsgCreditDeposit).Sender != sender {
		t.Fatal(msgs, e)
	}
	for _, bad := range []string{`{"version":2,"network":"regtest","credits":[]}`, `{"version":1,"network":"mainnet"}`, `{"amount":123}`, string(raw) + ` {}`} {
		if _, e := buildDepositMessages(strings.NewReader(bad), sender); e == nil {
			t.Fatal("bad bundle accepted")
		}
	}
	for _, name := range []string{"deposit-btc", "credit-deposit"} {
		found := false
		for _, c := range GetTxCmd().Commands() {
			if c.Name() == name {
				found = true
			}
		}
		if !found {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"credit", "source", "journal", "reserve-summary", "classify-deposit"} {
		found := false
		for _, c := range GetQueryCmd().Commands() {
			if c.Name() == name {
				found = true
			}
		}
		if !found {
			t.Fatal(name)
		}
	}
}
