package eventcodec

import (
	"github.com/cosmos/gogoproto/proto"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"testing"
)

func TestDecodeVersionAndAmounts(t *testing.T) {
	for _, amount := range []string{"", "01", "-1", "+1", "1e2"} {
		m := &spot.BusinessBalanceEventV1{Account: &spot.AccountRef{Owner: "owner", EndpointKind: "subaccount", AccountType: 2}, TotalQuantums: amount, StatefulReservedQuantums: "0"}
		b, _ := proto.Marshal(m)
		if _, err := Decode("spot_balance", 1, b); err == nil {
			t.Errorf("accepted invalid canonical amount %q", amount)
		}
	}
	m := &spot.BusinessBalanceEventV1{Account: &spot.AccountRef{Owner: "owner", EndpointKind: "subaccount", AccountType: 2}, TotalQuantums: "9007199254740993", StatefulReservedQuantums: "0", OrderEpoch: 9007199254740995}
	b, _ := proto.Marshal(m)
	v, err := Decode("spot_balance", 1, b)
	if err != nil {
		t.Fatal(err)
	}
	got := v.(*spot.BusinessBalanceEventV1)
	if got.TotalQuantums != m.TotalQuantums || got.OrderEpoch != m.OrderEpoch {
		t.Fatal("integer precision loss")
	}
	if _, err = Decode("spot_balance", 2, b); err == nil {
		t.Fatal("accepted unsupported version")
	}
	if _, err = Decode("unknown", 1, b); err == nil {
		t.Fatal("accepted unknown subtype")
	}
	if _, err = Decode("spot_balance", 1, []byte{0xff}); err == nil {
		t.Fatal("accepted malformed wire")
	}
}

func TestRejectMissingIdentityAndInvalidAccountType(t *testing.T) {
	for _, account := range []*spot.AccountRef{nil, {Owner: "owner", AccountType: 255, EndpointKind: "subaccount"}, {Owner: "owner", AccountType: 2, EndpointKind: "bank"}, {Owner: "", AccountType: 2, EndpointKind: "subaccount"}} {
		m := &spot.BusinessBalanceEventV1{Account: account, TotalQuantums: "10", StatefulReservedQuantums: "0"}
		raw, _ := proto.Marshal(m)
		if _, e := Decode("spot_balance", 1, raw); e == nil {
			t.Fatalf("invalid identity accepted: %+v", account)
		}
	}
	for _, kind := range []string{"spot_account", "spot_transfer", "spot_order", "spot_fill", "spot_operation_skipped", "btc_address", "btc_deposit", "btc_withdrawal"} {
		if _, e := Decode(kind, 1, nil); e == nil {
			t.Errorf("missing event body accepted: %s", kind)
		}
	}
}
