package types

import (
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

func DefaultWithdrawalParams() WithdrawalParams {
	return WithdrawalParamsFromCore(redemption.DefaultPolicy(), 0)
}
func WithdrawalParamsFromCore(p redemption.Policy, v uint64) WithdrawalParams {
	return WithdrawalParams{Enabled: p.Enabled, Version: v, MinimumOutputSat: p.MinimumOutputSat, MinGrossSat: p.MinGrossSat, MaxGrossSat: p.MaxGrossSat, MinRate: p.MinRate, MaxRate: p.MaxRate, MaxFeeSat: p.MaxFeeSat, Ttl: p.TTL, MaxOpen: p.MaxOpen, PerOwnerOpen: p.PerOwnerOpen}
}
func (p WithdrawalParams) Core() redemption.Policy {
	return redemption.Policy{Enabled: p.Enabled, MinimumOutputSat: p.MinimumOutputSat, MinGrossSat: p.MinGrossSat, MaxGrossSat: p.MaxGrossSat, MinRate: p.MinRate, MaxRate: p.MaxRate, MaxFeeSat: p.MaxFeeSat, TTL: p.Ttl, MaxOpen: p.MaxOpen, PerOwnerOpen: p.PerOwnerOpen}
}
func (p WithdrawalParams) Validate() error {
	if p.Enabled && p.Version == 0 {
		return redemption.ErrInvalid
	}
	return p.Core().Validate()
}
func (p Params) EffectiveWithdrawalParams() WithdrawalParams {
	if p.Withdrawal == nil {
		return DefaultWithdrawalParams()
	}
	return *p.Withdrawal
}
func WithdrawalScript(address string) ([]byte, error) {
	a, e := btcutil.DecodeAddress(address, &chaincfg.RegressionNetParams)
	if e != nil {
		return nil, e
	}
	t, ok := a.(*btcutil.AddressTaproot)
	if !ok || !t.IsForNet(&chaincfg.RegressionNetParams) {
		return nil, redemption.ErrInvalid
	}
	return append([]byte{0x51, 0x20}, t.ScriptAddress()...), nil
}
func WithdrawalID(b []byte) (id [32]byte, e error) {
	if len(b) != 32 {
		return id, redemption.ErrInvalid
	}
	copy(id[:], b)
	if id == ([32]byte{}) {
		return id, redemption.ErrInvalid
	}
	return id, nil
}
func validSigner(s string) error { _, e := sdk.AccAddressFromBech32(s); return e }
func (m MsgConfigureWithdrawalParams) ValidateBasic() error {
	if e := validSigner(m.Authority); e != nil {
		return e
	}
	if m.Params.Version == 0 {
		return redemption.ErrInvalid
	}
	return m.Params.Validate()
}
func (m MsgRequestWithdrawal) ValidateBasic() error {
	if e := validSigner(m.Owner); e != nil {
		return e
	}
	if len(m.ClientId) != 16 || len(m.Destination) > 128 {
		return redemption.ErrInvalid
	}
	if _, e := WithdrawalScript(m.Destination); e != nil {
		return e
	}
	if m.GrossSat == 0 || m.GrossSat > redemption.MaxMoney || m.MinReceiveSat == 0 || m.MinReceiveSat >= m.GrossSat || m.MaxFeeSat == 0 || m.MaxFeeSat >= m.GrossSat {
		return redemption.ErrInvalid
	}
	return nil
}
func (m MsgProposeWithdrawalPlan) ValidateBasic() error {
	if e := validSigner(m.Sender); e != nil {
		return e
	}
	if _, e := WithdrawalID(m.RequestId); e != nil {
		return e
	}
	if len(m.Inputs) == 0 || len(m.Inputs) > 16 || m.FeeRateSatVb < 1 || m.FeeRateSatVb > 100 {
		return redemption.ErrInvalid
	}
	for _, v := range m.Inputs {
		if len(v.Txid) != 32 {
			return redemption.ErrInvalid
		}
	}
	return nil
}
func (m MsgRevokeWithdrawalPlan) ValidateBasic() error {
	if e := validSigner(m.Owner); e != nil {
		return e
	}
	_, e := WithdrawalID(m.RequestId)
	return e
}
func (m MsgCancelWithdrawal) ValidateBasic() error {
	if e := validSigner(m.Owner); e != nil {
		return e
	}
	_, e := WithdrawalID(m.RequestId)
	return e
}
