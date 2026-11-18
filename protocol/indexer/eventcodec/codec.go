// Package eventcodec decodes versioned public spot and Bitcoin facts.
package eventcodec

import (
	"encoding/hex"
	"fmt"
	"github.com/cosmos/gogoproto/proto"
	btc "github.com/dydxprotocol/v4-chain/protocol/indexer/btc/v1"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"math/big"
	"reflect"
	"regexp"
)

var decimal = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

// Decode rejects unknown versions and noncanonical unsigned quantities.
func Decode(subtype string, version uint32, data []byte) (proto.Message, error) {
	if version != 1 {
		return nil, fmt.Errorf("unsupported event version %d", version)
	}
	var m proto.Message
	switch subtype {
	case "spot_account":
		m = &spot.BusinessAccountEventV1{}
	case "spot_balance":
		m = &spot.BusinessBalanceEventV1{}
	case "spot_transfer":
		m = &spot.BusinessTransferEventV1{}
	case "spot_order":
		m = &spot.SpotOrderEventV1{}
	case "spot_fill":
		m = &spot.SpotFillEventV1{}
	case "spot_operation_skipped":
		m = &spot.SpotOperationSkippedEventV1{}
	case "spot_asset_policy":
		m = &spot.SpotAssetPolicyEventV1{}
	case "spot_market":
		m = &spot.SpotMarketEventV1{}
	case "btc_address":
		m = &btc.BTCAddressEventV1{}
	case "btc_deposit":
		m = &btc.BTCDepositEventV1{}
	case "btc_withdrawal":
		m = &btc.BTCWithdrawalEventV1{}
	case "btc_bridge_summary":
		m = &btc.BTCBridgeSummaryEventV1{}
	default:
		return nil, fmt.Errorf("unknown event subtype %q", subtype)
	}
	if err := proto.Unmarshal(data, m); err != nil {
		return nil, err
	}
	if err := Validate(m); err != nil {
		return nil, err
	}
	return m, nil
}

// Validate checks the wire contract without importing any business keepers.
func Validate(m proto.Message) error {
	if m == nil || reflect.ValueOf(m).IsNil() {
		return fmt.Errorf("nil event")
	}
	quantities := map[string]bool{"TotalQuantums": true, "StatefulReservedQuantums": true, "AmountQuantums": true, "Quantums": true, "Subticks": true, "TotalFilled": true, "RemainingQuantums": true, "BaseQuantums": true, "QuoteQuantums": true, "MakerFeeQuoteQuantums": true, "TakerFeeQuoteQuantums": true, "TotalFilledMaker": true, "TotalFilledTaker": true, "StepBaseQuantums": true, "SubticksPerTick": true, "AmountSat": true, "CreditedAmountSat": true, "DestinationAmountSat": true, "FeeSat": true, "ChangeSat": true, "BurnDeltaSat": true, "ReserveSat": true, "SupplySat": true, "UnissuedSat": true, "LockedSat": true, "DeficitSat": true}
	v := reflect.ValueOf(m).Elem()
	typ := v.Type()
	for i := 0; i < v.NumField(); i++ {
		name := typ.Field(i).Name
		if !quantities[name] {
			continue
		}
		s := v.Field(i).String()
		if order, ok := m.(*spot.SpotOrderEventV1); ok && !order.SnapshotAvailable && s == "" {
			continue
		}
		if s == "" && (typ.Name() == "BTCDepositEventV1" || typ.Name() == "BTCWithdrawalEventV1") {
			continue
		}
		if !decimal.MatchString(s) {
			return fmt.Errorf("invalid quantity %s", name)
		}
	}
	if b, ok := m.(*spot.BusinessBalanceEventV1); ok {
		if b.Account == nil || b.Account.Owner == "" {
			return fmt.Errorf("missing account")
		}
		total, _ := new(big.Int).SetString(b.TotalQuantums, 10)
		reserved, _ := new(big.Int).SetString(b.StatefulReservedQuantums, 10)
		if reserved.Cmp(total) > 0 {
			return fmt.Errorf("reservation exceeds total")
		}
	}
	validAccount := func(a *spot.AccountRef) bool {
		return a != nil && a.Owner != "" && a.AccountType <= 3 && (a.EndpointKind == "subaccount" || ((a.EndpointKind == "bank" || a.EndpointKind == "module") && a.AccountType == 0 && a.Number == 0))
	}
	validOrder := func(o *spot.SpotOrderRef) bool {
		return o != nil && validAccount(o.Account) && o.Account.AccountType == 2 && o.Account.EndpointKind == "subaccount"
	}
	validHash := func(s string) bool {
		if len(s) != 64 {
			return false
		}
		_, e := hex.DecodeString(s)
		return e == nil
	}
	switch e := m.(type) {
	case *spot.BusinessAccountEventV1:
		if !validAccount(e.Account) || e.Transition == "" {
			return fmt.Errorf("missing account transition")
		}
	case *spot.BusinessBalanceEventV1:
		if !validAccount(e.Account) || (e.Account.AccountType != 2 && e.Account.AccountType != 3) {
			return fmt.Errorf("invalid business account")
		}
	case *spot.BusinessTransferEventV1:
		if !validAccount(e.Sender) || !validAccount(e.Recipient) {
			return fmt.Errorf("invalid transfer endpoints")
		}
	case *spot.SpotOrderEventV1:
		if !validOrder(e.Order) || e.Transition == "" || (!e.SnapshotAvailable && e.Transition != "removed") {
			return fmt.Errorf("invalid order snapshot")
		}
	case *spot.SpotFillEventV1:
		if !validOrder(e.MakerOrder) || !validOrder(e.TakerOrder) {
			return fmt.Errorf("invalid fill order")
		}
	case *spot.SpotOperationSkippedEventV1:
		reasons := map[string]bool{"INSUFFICIENT_BALANCE": true, "ORDER_EPOCH_MISMATCH": true, "ORDER_LIFECYCLE_INVALID": true, "MARKET_NOT_TRADABLE": true, "ASSET_NOT_TRADABLE": true, "FEE_CAP_EXCEEDED": true, "QUOTE_NOT_POSITIVE": true, "SELLER_NET_QUOTE_NOT_POSITIVE": true}
		if !validOrder(e.Order) || !reasons[e.Reason] {
			return fmt.Errorf("invalid skipped operation")
		}
	case *btc.BTCAddressEventV1:
		if e.Owner == "" || e.Network == "" || e.Transition == "" || !validHash(e.GenesisHash) {
			return fmt.Errorf("invalid address identity")
		}
	case *btc.BTCDepositEventV1:
		if !validHash(e.GenesisHash) || !validHash(e.Txid) || e.Transition == "" {
			return fmt.Errorf("invalid deposit identity")
		}
	case *btc.BTCWithdrawalEventV1:
		if !validHash(e.RequestId) || e.Owner == "" || e.Transition == "" || !decimal.MatchString(e.BurnDeltaSat) {
			return fmt.Errorf("invalid withdrawal identity")
		}
	}

	return nil
}
