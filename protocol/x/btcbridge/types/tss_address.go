package types

import (
	"bytes"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

var (
	ErrAddressPolicy            = errorsmod.Register(ModuleName, 23, "invalid TSS address policy")
	ErrAddressRegistryMigration = errorsmod.Register(ModuleName, 24, "legacy address registry requires explicit migration")
	ErrAddressDerivationBlocked = errorsmod.Register(ModuleName, 25, "bounded public address derivation blocked")
)

func (m MsgConfigureTSSAddressPolicy) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Authority); e != nil {
		return ErrAddressPolicy
	}
	if m.ExpectedPolicyVersion == ^uint64(0) || len(m.WalletId) != 32 || len(m.RootId) != 32 || bytes.Equal(m.WalletId, make([]byte, 32)) || bytes.Equal(m.RootId, make([]byte, 32)) || m.GenerationRule != 1 || m.Branch != 0 {
		return ErrAddressPolicy
	}
	return nil
}
func (m MsgFinalizeDerivedDepositAddress) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Sender); e != nil {
		return ErrGenerationEvidence
	}
	if _, e := sdk.AccAddressFromBech32(m.Recipient); e != nil {
		return ErrGenerationEvidence
	}
	if m.RequestId == 0 {
		return ErrGenerationEvidence
	}
	return nil
}
