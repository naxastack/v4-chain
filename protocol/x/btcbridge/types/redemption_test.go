package types

import (
	"bytes"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"testing"
)

func TestWithdrawalParamsAndBasicValidation(t *testing.T) {
	p := DefaultWithdrawalParams()
	if p.Enabled || p.Validate() != nil {
		t.Fatal(p)
	}
	p.Enabled = true
	if p.Validate() == nil {
		t.Fatal("unversioned enabled policy")
	}
	p.Version = 1
	if p.Validate() != nil {
		t.Fatal(p)
	}
	for _, network := range []*chaincfg.Params{&chaincfg.MainNetParams, &chaincfg.TestNet3Params} {
		a, _ := btcutil.NewAddressTaproot(bytes.Repeat([]byte{3}, 32), network)
		if _, e := WithdrawalScript(a.EncodeAddress()); e == nil {
			t.Fatal("foreign network")
		}
	}
	a, _ := btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{3}, 20), &chaincfg.RegressionNetParams)
	if _, e := WithdrawalScript(a.EncodeAddress()); e == nil {
		t.Fatal("unsupported destination")
	}
	m := MsgProposeWithdrawalPlan{Sender: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), RequestId: bytes.Repeat([]byte{3}, 32), FeeRateSatVb: 1}
	for i := 0; i < 17; i++ {
		m.Inputs = append(m.Inputs, WithdrawalOutpoint{Txid: bytes.Repeat([]byte{byte(i + 1)}, 32)})
	}
	if m.ValidateBasic() == nil {
		t.Fatal("unbounded input list")
	}
}
