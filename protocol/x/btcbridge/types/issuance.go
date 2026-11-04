package types

import (
	"errors"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
)

var (
	ErrInvalidCredit     = errorsmod.Register(ModuleName, 20, "invalid Bitcoin deposit credit")
	ErrCreditUnavailable = errorsmod.Register(ModuleName, 21, "Bitcoin deposit is not eligible for credit")
	ErrIssuanceDisabled  = errorsmod.Register(ModuleName, 22, "Bitcoin asset issuance is disabled or paused")
)

func DefaultIssuanceParams() *IssuanceParams {
	c := issuance.TestConfig()
	f := classification.DefaultFactLimits()
	return &IssuanceParams{AssetId: c.Binding.AssetID, Denom: c.Binding.Denom, PerOutputSat: c.Limits.PerOutputSat, PerBlockSat: c.Limits.PerBlockSat, WindowSat: c.Limits.WindowSat, WindowBlocks: c.Limits.WindowBlocks, MaxCredits: c.Limits.MaxCredits, MaxInputs: 16, MaxOutputs: 64, MaxFactRecords: f.MaxRecords, MaxFactBytes: f.MaxBytes, MaxPositions: f.MaxPositions, MaxSpends: f.MaxSpends}
}
func (p Params) EffectiveIssuanceParams() IssuanceParams {
	if p.Issuance == nil {
		return *DefaultIssuanceParams()
	}
	return *p.Issuance
}
func (p IssuanceParams) Core() issuance.Config {
	c := issuance.TestConfig()
	c.Enabled = p.Enabled
	c.Binding.AssetID = p.AssetId
	c.Binding.Denom = p.Denom
	c.Limits = issuance.Limits{PerOutputSat: p.PerOutputSat, PerBlockSat: p.PerBlockSat, WindowSat: p.WindowSat, WindowBlocks: p.WindowBlocks, MaxCredits: p.MaxCredits}
	return c
}
func (p IssuanceParams) ClassificationLimits() classification.Limits {
	return classification.Limits{MaxInputs: p.MaxInputs, MaxOutputs: p.MaxOutputs}
}
func (p IssuanceParams) FactLimits() classification.FactLimits {
	return classification.FactLimits{MaxRecords: p.MaxFactRecords, MaxBytes: p.MaxFactBytes, MaxPositions: p.MaxPositions, MaxSpends: p.MaxSpends}
}
func (p IssuanceParams) Validate() error {
	if e := p.Core().Validate(); e != nil {
		return e
	}
	if e := p.ClassificationLimits().Validate(); e != nil {
		return e
	}
	return p.FactLimits().Validate()
}
func (m MsgCreditDeposit) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Sender); e != nil {
		return ErrInvalidCredit
	}
	if m.RuleVersion != 1 || m.TxRef == nil || m.Vout >= 64 || len(m.PrevoutRefs) > 16 {
		return ErrInvalidCredit
	}
	if _, e := m.TxRef.Core(); e != nil {
		return e
	}
	for _, r := range m.PrevoutRefs {
		if _, e := r.Core(); e != nil {
			return e
		}
	}
	return nil
}
func (m MsgCreditDeposit) CoreRefs() (evidence.Ref, []evidence.Ref, error) {
	if m.TxRef == nil {
		return evidence.Ref{}, nil, ErrInvalidCredit
	}
	r, e := m.TxRef.Core()
	if e != nil {
		return r, nil, e
	}
	out := make([]evidence.Ref, 0, len(m.PrevoutRefs))
	for _, x := range m.PrevoutRefs {
		p, e := x.Core()
		if e != nil {
			return r, nil, e
		}
		out = append(out, p)
	}
	return r, out, nil
}

// ValidateCreditMessageOrder is deterministic and shared by ante and proposal
// material resolution. It does not introduce a cross-transaction spend veto.
func ValidateCreditMessageOrder(msgs []sdk.Msg) error {
	seen := false
	for _, m := range msgs {
		switch m.(type) {
		case *MsgCreditDeposit:
			seen = true
		case *MsgSubmitTxEvidence:
			if seen {
				return errors.New("Bitcoin proofs must precede credits within one SDK transaction")
			}
		}
	}
	return nil
}
