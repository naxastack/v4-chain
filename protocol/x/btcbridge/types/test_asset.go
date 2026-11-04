package types

import (
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
)

// IsolatedTestBTCAsset returns an explicit regtest fixture, not a default-genesis
// mutation or a production asset allocation. Hosts must reject ID/denom conflicts.
func IsolatedTestBTCAsset() (assettypes.Asset, assettypes.AssetPolicy, banktypes.Metadata) {
	asset := assettypes.Asset{Id: 2, Symbol: "TBTC", Denom: "naxabtc", DenomExponent: -8, AtomicResolution: -8}
	policy := assettypes.AssetPolicy{AssetId: 2, Status: assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, DepositsEnabled: true, WithdrawalsEnabled: true, SpotTradingEnabled: true, PerpetualEnabled: false}
	metadata := banktypes.Metadata{Description: "TEST REGTEST ONLY: naxa Bitcoin mapped asset", Base: "naxabtc", Display: "tbtc", Name: "naxa Regtest Bitcoin", Symbol: "TBTC", DenomUnits: []*banktypes.DenomUnit{{Denom: "naxabtc", Exponent: 0}, {Denom: "tbtc", Exponent: 8}}}
	return asset, policy, metadata
}
