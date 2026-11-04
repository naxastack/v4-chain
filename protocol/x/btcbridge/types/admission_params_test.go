package types

import "testing"

func TestAdmissionParamsLegacyDefaultsAndBounds(t *testing.T) {
	p := DefaultParams()
	if p.EffectiveAdmissionParams() != DefaultAdmissionParams() {
		t.Fatal("legacy defaults differ")
	}
	for _, bad := range []AdmissionParams{{}, {MaxProofs: 33, MaxNeeds: 128, MaxBlocks: 8, MaxRawTxTotal: 1 << 20}, {MaxProofs: 32, MaxNeeds: 129, MaxBlocks: 8, MaxRawTxTotal: 1 << 20}, {MaxProofs: 32, MaxNeeds: 128, MaxBlocks: 9, MaxRawTxTotal: 1 << 20}, {MaxProofs: 32, MaxNeeds: 128, MaxBlocks: 8, MaxRawTxTotal: (1 << 20) + 1}} {
		p.Admission = &bad
		if p.Validate() == nil {
			t.Fatal("invalid shared budget accepted", bad)
		}
	}
	small := AdmissionParams{MaxProofs: 1, MaxNeeds: 1, MaxBlocks: 1, MaxRawTxTotal: 1024}
	p.Admission = &small
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}
