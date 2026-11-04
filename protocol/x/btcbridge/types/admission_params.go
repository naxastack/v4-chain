package types

import "errors"

func DefaultAdmissionParams() AdmissionParams {
	return AdmissionParams{MaxProofs: 32, MaxNeeds: 128, MaxBlocks: 8, MaxRawTxTotal: 1 << 20}
}

// Missing legacy budgets resolve to the same frozen bounded defaults everywhere.
func (p Params) EffectiveAdmissionParams() AdmissionParams {
	if p.Admission == nil {
		return DefaultAdmissionParams()
	}
	return *p.Admission
}
func (p AdmissionParams) Validate() error {
	if p.MaxProofs == 0 || p.MaxProofs > 32 || p.MaxNeeds == 0 || p.MaxNeeds > 128 || p.MaxBlocks == 0 || p.MaxBlocks > 8 || p.MaxRawTxTotal == 0 || p.MaxRawTxTotal > 1<<20 {
		return errors.New("invalid isolated BTC proposal budgets")
	}
	return nil
}
