package types

import "testing"

func TestMappedBTCPolicyCannotEnablePerpetual(t *testing.T) {
	asset := Asset{Id: 2, Denom: "naxabtc"}
	policy := AssetPolicy{AssetId: 2, Status: AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, WithdrawalsEnabled: true}
	if e := ValidateAssetPolicyForAsset(asset, policy); e != nil {
		t.Fatal(e)
	}
	policy.PerpetualEnabled = true
	if e := ValidateAssetPolicyForAsset(asset, policy); e != ErrAssetPerpetualDisabled {
		t.Fatal(e)
	}
	asset.Denom = "other"
	if e := ValidateAssetPolicyForAsset(asset, policy); e != nil {
		t.Fatal("existing asset behavior changed", e)
	}
}
