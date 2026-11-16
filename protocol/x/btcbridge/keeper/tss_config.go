package keeper

import (
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// WithTSSAuthority must be wired to the governance module account, not a local
// wallet. Gov executes the message internally; the module has no signing key.
func (k Keeper) WithTSSAuthority(authority string) Keeper {
	if _, e := sdk.AccAddressFromBech32(authority); e != nil {
		panic("invalid TSS governance authority")
	}
	k.tssAuthority = authority
	return k
}
func tssCommitteeKey(pending bool, wallet []byte) []byte {
	prefix := "btc/tss/v1/current/"
	if pending {
		prefix = "btc/tss/v1/pending/"
	}
	return append([]byte(prefix), wallet...)
}
func (k Keeper) readTSSCommittee(ctx sdk.Context, wallet []byte, pending bool) (types.TSSCommittee, bool, error) {
	var c types.TSSCommittee
	if len(wallet) != 32 {
		return c, false, errors.New("invalid wallet id")
	}
	raw := ctx.KVStore(k.storeKey).Get(tssCommitteeKey(pending, wallet))
	if raw == nil {
		return c, false, nil
	}
	if len(raw) > 65536 {
		return c, false, errors.New("oversize TSS committee state")
	}
	if e := c.Unmarshal(raw); e != nil {
		return c, false, e
	}
	if e := c.Validate(); e != nil {
		return c, false, e
	}
	return c, true, nil
}
func (k Keeper) CurrentTSSCommittee(ctx sdk.Context, wallet []byte) (types.TSSCommittee, bool, error) {
	return k.readTSSCommittee(ctx, wallet, false)
}
func (k Keeper) PendingTSSCommittee(ctx sdk.Context, wallet []byte) (types.TSSCommittee, bool, error) {
	return k.readTSSCommittee(ctx, wallet, true)
}

// ProposeTSSConfig records a candidate only. Authorization, SDK readiness and
// activation remain separate transitions and cannot be inferred from this row.
func (k Keeper) ProposeTSSConfig(ctx sdk.Context, m types.MsgProposeTSSConfig) error {
	if k.tssAuthority == "" || m.Authority != k.tssAuthority {
		return errors.New("TSS governance authority required")
	}
	if e := m.ValidateBasic(); e != nil {
		return e
	}
	old, found, e := k.CurrentTSSCommittee(ctx, m.Committee.WalletId)
	if e != nil {
		return e
	}
	if found {
		if e = k.CheckUnsignedRoot(ctx, old.RootId); e != nil {
			return e
		}
	}
	if (!found && m.ExpectedVersion != 0) || (found && old.Version != m.ExpectedVersion) {
		return errors.New("stale TSS configuration")
	}
	if _, pending, e := k.PendingTSSCommittee(ctx, m.Committee.WalletId); e != nil {
		return e
	} else if pending {
		return errors.New("TSS candidate already exists")
	}
	if !found && m.Committee.Status != "Uninitialized" {
		return errors.New("initial TSS committee required")
	}
	if found && (m.Committee.Status != "Candidate" || m.Committee.Epoch != old.Epoch+1 || old.Epoch == ^uint64(0) || string(m.Committee.RootId) != string(old.RootId)) {
		return errors.New("invalid TSS maintenance candidate")
	}
	raw, e := m.Committee.Marshal()
	if e != nil {
		return e
	}
	if len(raw) > 65536 {
		return errors.New("oversize TSS committee")
	}
	ctx.KVStore(k.storeKey).Set(tssCommitteeKey(true, m.Committee.WalletId), raw)
	return nil
}
