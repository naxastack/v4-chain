package types

import (
	errorsmod "cosmossdk.io/errors"
	"errors"
	"fmt"
	"github.com/cosmos/cosmos-sdk/codec"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
)

const ModuleName = "btcbridge"
const StoreKey = ModuleName

var (
	ErrDisabled         = errorsmod.Register(ModuleName, 2, "Bitcoin header module is disabled")
	ErrInvalidHeaders   = errorsmod.Register(ModuleName, 3, "invalid Bitcoin header request")
	ErrNetwork          = errorsmod.Register(ModuleName, 4, "Bitcoin network or rule mismatch")
	ErrRecovery         = errorsmod.Register(ModuleName, 5, "Bitcoin header recovery is required")
	ErrBudget           = errorsmod.Register(ModuleName, 6, "Bitcoin context budget exhausted; retry a smaller batch")
	ErrMissingParent    = errorsmod.Register(ModuleName, 7, "Bitcoin header parent unavailable; retry after supplying ancestors")
	ErrFutureHeader     = errorsmod.Register(ModuleName, 8, "Bitcoin header time is ahead of consensus time; retry later")
	ErrStateUnavailable = errorsmod.Register(ModuleName, 9, "Bitcoin header state unavailable")
)

func DefaultParams() Params {
	return Params{Enabled: false, Network: "regtest", RuleVersion: 1, MaxBatch: 128, MaxRecords: 100000, MaxRollback: 128, Evidence: DefaultEvidenceParams()}
}
func DefaultGenesis() *GenesisState { return &GenesisState{Params: DefaultParams()} }
func (p Params) HeaderConfig() headers.Config {
	return headers.Config{Network: p.Network, MaxBatch: int(p.MaxBatch), MaxRecords: int(p.MaxRecords), MaxRollback: int(p.MaxRollback)}
}
func (p Params) Validate() error {
	if p.RuleVersion != 1 || p.Network != "regtest" {
		return fmt.Errorf("only isolated regtest rule 1 is supported")
	}
	_, e := headers.New(p.HeaderConfig())
	if e != nil {
		return e
	}
	ep := p.EffectiveEvidenceParams()
	if ep.Enabled && !p.Enabled {
		return errors.New("evidence cannot enable a disabled header module")
	}
	if e := ep.Validate(); e != nil {
		return e
	}
	if e := p.EffectiveAdmissionParams().Validate(); e != nil {
		return e
	}
	ip := p.EffectiveIssuanceParams()
	if ip.Enabled && (!p.Enabled || !ep.Enabled) {
		return errors.New("issuance requires enabled headers and evidence")
	}
	if e := ip.Validate(); e != nil {
		return e
	}
	wp := p.EffectiveWithdrawalParams()
	if wp.Enabled && !ip.Enabled {
		return errors.New("withdrawals require issuance")
	}
	return wp.Validate()
}
func (g GenesisState) Validate() error {
	if len(g.WithdrawalSnapshot) > 128<<20 {
		return errors.New("withdrawal snapshot exceeds 128 MiB")
	}
	if g.MigrateLegacyFacts && (len(g.IssuanceSnapshot) > 0 || !g.Params.EffectiveIssuanceParams().Enabled || g.Evidence == nil || len(g.Evidence.Snapshot) == 0) {
		return errors.New("legacy fact migration requires enabled issuance, prior evidence and no replacement ledger")
	}
	if len(g.IssuanceSnapshot) > 64<<20 {
		return errors.New("issuance snapshot exceeds 64 MiB")
	}
	if e := g.Params.Validate(); e != nil {
		return e
	}
	if len(g.HeaderSnapshot) > 64<<20 {
		return errors.New("Bitcoin genesis snapshot exceeds 64 MiB")
	}
	if g.Evidence != nil && (len(g.Evidence.Snapshot) > 64<<20 || (g.Evidence.MigrateLegacy && len(g.Evidence.Snapshot) == 0)) {
		return errors.New("invalid evidence genesis snapshot/migration")
	}
	if g.Registry != nil {
		if _, e := g.Registry.Config.Core(g.Registry.Config.NaxaChainId); e != nil {
			return e
		}
		if g.Registry.Config.Enabled && !g.Params.Enabled {
			return errors.New("registry cannot enable a disabled header module")
		}
		if len(g.Registry.DerivedSnapshot) > 128<<20 {
			return errors.New("derived address registry snapshot exceeds 128 MiB")
		}
		if len(g.Registry.Snapshot) > 1<<20 {
			return errors.New("registry snapshot exceeds 1 MiB")
		}
	}
	return nil
}
func (m MsgSubmitHeaders) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Sender); e != nil {
		return errorsmod.Wrap(ErrInvalidHeaders, "invalid sender")
	}
	if m.Network != "regtest" || m.RuleVersion != 1 {
		return ErrNetwork
	}
	if len(m.Headers) < 1 || len(m.Headers) > 128 {
		return errorsmod.Wrap(ErrInvalidHeaders, "batch length must be 1..128")
	}
	for _, h := range m.Headers {
		if len(h) != 80 {
			return errorsmod.Wrap(ErrInvalidHeaders, "each header must contain exactly 80 bytes")
		}
	}
	return nil
}
func RegisterCodec(cdc *codec.LegacyAmino) {
	cdc.RegisterConcrete(&MsgAuthorizeWithdrawal{}, "naxa/btcbridge/authorize-withdrawal", nil)
	cdc.RegisterConcrete(&MsgStartWithdrawalSignAttempt{}, "naxa/btcbridge/start-withdrawal-sign-attempt", nil)
	cdc.RegisterConcrete(&MsgSubmitWithdrawalSignature{}, "naxa/btcbridge/submit-withdrawal-signature", nil)
	cdc.RegisterConcrete(&MsgSettleWithdrawalPayment{}, "naxa/btcbridge/settle-withdrawal-payment", nil)
	cdc.RegisterConcrete(&MsgConfigureWithdrawalParams{}, "naxa/btcbridge/configure-withdrawal-params", nil)
	cdc.RegisterConcrete(&MsgRequestWithdrawal{}, "naxa/btcbridge/request-withdrawal", nil)
	cdc.RegisterConcrete(&MsgProposeWithdrawalPlan{}, "naxa/btcbridge/propose-withdrawal-plan", nil)
	cdc.RegisterConcrete(&MsgRevokeWithdrawalPlan{}, "naxa/btcbridge/revoke-withdrawal-plan", nil)
	cdc.RegisterConcrete(&MsgCancelWithdrawal{}, "naxa/btcbridge/cancel-withdrawal", nil)

	cdc.RegisterConcrete(&MsgConfigureTSSAddressPolicy{}, "naxa/btcbridge/configure-tss-address-policy", nil)
	cdc.RegisterConcrete(&MsgFinalizeDerivedDepositAddress{}, "naxa/btcbridge/finalize-derived-deposit-address", nil)
	cdc.RegisterConcrete(&MsgCreditDeposit{}, "naxa/btcbridge/credit-deposit", nil)
	cdc.RegisterConcrete(&MsgSubmitHeaders{}, "naxa/btcbridge/submit-headers", nil)
	cdc.RegisterConcrete(&MsgSubmitTxEvidence{}, "naxa/btcbridge/submit-tx-evidence", nil)
	cdc.RegisterConcrete(&MsgRequestDepositAddress{}, "naxa/btcbridge/request-deposit-address", nil)
	cdc.RegisterConcrete(&MsgFinalizeDepositAddress{}, "naxa/btcbridge/finalize-deposit-address", nil)
}
func RegisterInterfaces(r cdctypes.InterfaceRegistry) {
	msgservice.RegisterMsgServiceDesc(r, &_Msg_serviceDesc)
}

var _ sdk.Msg = (*MsgSubmitHeaders)(nil)
