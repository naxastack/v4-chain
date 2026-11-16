package keeper

import (
	"bytes"

	storetypes "cosmossdk.io/store/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// PaymentCandidates seeks directly into a dedicated index and scans at most
// limit rows. After is the last scanned permit, not a filtered result cursor.
func (k Keeper) PaymentCandidates(ctx sdk.Context, after [32]byte, limit uint32) (broadcast.View, error) {
	out := broadcast.View{ChainID: ctx.ChainID(), BitcoinGenesis: types.EvidenceConfig().Genesis}
	if limit == 0 {
		limit = 8
	}
	if limit > 8 {
		return out, redemption.ErrLimit
	}
	prefix := redemption.PaymentPendingPrefix()
	start := bytes.Clone(prefix)
	if after != ([32]byte{}) {
		start = append(redemption.PaymentPendingKey(after), 0)
	}
	it := ctx.KVStore(k.storeKey).Iterator(start, storetypes.PrefixEndBytes(prefix))
	defer it.Close()
	reader := sdkReader{ctx.KVStore(k.storeKey)}
	for ; it.Valid() && len(out.IDs) < int(limit); it.Next() {
		if e := it.Error(); e != nil {
			return out, e
		}
		id, e := redemption.PermitFromPaymentPendingKey(it.Key())
		if e != nil {
			return out, e
		}
		request, ok, e := redemption.PaymentPendingRequest(reader, id)
		if e != nil {
			return out, e
		}
		if !ok {
			return out, redemption.ErrState
		}
		permit, ok, e := redemption.GetPermitByID(reader, id)
		if e != nil {
			return out, e
		}
		if !ok || permit.RequestID != request {
			return out, redemption.ErrState
		}
		out.IDs = append(out.IDs, id)
		out.Next = id
	}
	// The pinned SDK cacheMergeIterator.Error reports ordinary exhaustion as
	// invalid. Check Error only while Valid, as the existing SDK queries do.
	if len(out.IDs) < int(limit) {
		out.Next = [32]byte{}
	}
	return out, nil
}
func (k Keeper) PaymentBroadcastView(ctx sdk.Context, q broadcast.Query) (broadcast.View, error) {
	if q.PermitID == ([32]byte{}) {
		return k.PaymentCandidates(ctx, q.After, q.Limit)
	}
	out := broadcast.View{ChainID: ctx.ChainID(), BitcoinGenesis: types.EvidenceConfig().Genesis}
	if q.After != ([32]byte{}) || q.Limit != 0 {
		return out, redemption.ErrInvalid
	}
	r := sdkReader{ctx.KVStore(k.storeKey)}
	p, ok, e := redemption.GetPermitByID(r, q.PermitID)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, redemption.ErrInvalid
	}
	c, checked, e := redemption.ValidateAuthorizedContract(r, p.RequestID)
	if e != nil {
		return out, e
	}
	if checked.ID != p.ID || p.ChainID != ctx.ChainID() || p.BitcoinGenesis != out.BitcoinGenesis {
		return out, redemption.ErrState
	}
	out.Contract = c
	out.Permit = p
	signed, ok, e := redemption.ReadSignedMetadata(r, p.RequestID)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, redemption.ErrState
	}
	out.Signed = &signed
	out.Phase, e = k.WithdrawalSettlementPhase(ctx, p.ID)
	if e != nil {
		return out, e
	}
	settled, found, e := redemption.GetSettlement(r, p.ID)
	if e != nil {
		return out, e
	}
	out.Displaced = found && settled.Displaced
	in, found, e := redemption.GetInclusion(r, p.ID)
	if e != nil {
		return out, e
	}
	if found {
		headers, e := k.evidenceHeaders(ctx)
		if e != nil {
			return out, e
		}
		h, e := headers.Lookup(in.Ref.BlockHash)
		out.CanonicalInclusion = e == nil && h.Ready && h.Canonical
	}
	return out, nil
}

// PaymentCandidatePageKey is shared by the internal and public query adapters.
func PaymentCandidatePageKey(raw []byte) (id [32]byte, err error) {
	if len(raw) != 0 && len(raw) != 32 {
		return id, redemption.ErrInvalid
	}
	copy(id[:], raw)
	return id, nil
}
