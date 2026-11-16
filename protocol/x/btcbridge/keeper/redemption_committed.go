package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	"encoding/hex"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
)

// SigningView is called synchronously by the app after Commit with a pinned
// query store. It returns public copies; neither Context nor store escapes.
func (k Keeper) SigningView(ctx sdk.Context, q authorization.Query) (authorization.View, error) {
	v := authorization.View{ChainID: ctx.ChainID()}
	if q.RequestID == ([32]byte{}) {
		limit := q.Limit
		if limit == 0 {
			limit = 20
		}
		if limit > 20 {
			return v, redemption.ErrLimit
		}
		prefix := redemption.PendingSignPrefix()
		start := append(bytes.Clone(prefix), []byte(hex.EncodeToString(q.After[:]))...)
		it := ctx.KVStore(k.storeKey).Iterator(start, storetypes.PrefixEndBytes(prefix))
		defer it.Close()
		for ; it.Valid(); it.Next() {
			if e := it.Error(); e != nil {
				return v, e
			}
			raw, e := hex.DecodeString(string(bytes.TrimPrefix(it.Key(), prefix)))
			if e != nil || len(raw) != 32 {
				return v, redemption.ErrState
			}
			var id [32]byte
			copy(id[:], raw)
			if id == q.After {
				continue
			}
			if len(v.Requests) == int(limit) {
				v.Next = v.Requests[len(v.Requests)-1]
				break
			}
			v.Requests = append(v.Requests, id)
		}
		return v, nil
	}
	w := sdkReader{ctx.KVStore(k.storeKey)}
	c, p, e := redemption.ValidateAuthorizedContract(w, q.RequestID)
	if e != nil {
		return v, e
	}
	v.Contract = c
	v.Permit = p
	if c.Request.State == redemption.Signed {
		s, ok, e := redemption.LoadSigned(w, q.RequestID)
		if e != nil {
			return v, e
		}
		if !ok {
			return v, redemption.ErrState
		}
		v.Signed = &s
		return v, nil
	}
	v.Attempt, _, e = redemption.LatestSignAttempt(w, q.RequestID)
	if e != nil {
		return v, e
	}
	if _, _, _, e = k.ValidateAuthorizedExecution(ctx, q.RequestID); e != nil {
		v.Reason = "execution_ineligible"
		return v, nil
	}
	root, e := k.LoadActiveAddressRoot(ctx, c.Plan.Inputs[0].WalletID[:], p.RootID[:])
	if e != nil {
		return v, e
	}
	if root.Epoch != p.Epoch {
		return v, redemption.ErrConflict
	}
	raw := ctx.KVStore(k.storeKey).Get(publicContextKey(c.Plan.Inputs[0].WalletID[:]))
	if e = maintenance.Decode(raw, &v.Public, 65536); e != nil {
		return v, e
	}
	if _, e = maintenance.Digest(v.Public); e != nil {
		return v, e
	}
	v.Executable = true
	return v, nil
}
