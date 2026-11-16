package keeper

import (
	"context"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (q queryServer) WithdrawalPaymentCandidates(c context.Context, msg *types.QueryWithdrawalPaymentCandidatesRequest) (*types.QueryWithdrawalPaymentCandidatesResponse, error) {
	if msg == nil || msg.Limit > 8 {
		return nil, redemption.ErrInvalid
	}
	after, e := PaymentCandidatePageKey(msg.PageKey)
	if e != nil {
		return nil, e
	}
	page, e := q.PaymentCandidates(sdk.UnwrapSDKContext(c), after, msg.Limit)
	if e != nil {
		return nil, e
	}
	out := &types.QueryWithdrawalPaymentCandidatesResponse{}
	for _, id := range page.IDs {
		out.PermitIds = append(out.PermitIds, append([]byte(nil), id[:]...))
	}
	if page.Next != ([32]byte{}) {
		out.NextKey = append([]byte(nil), page.Next[:]...)
	}
	return out, nil
}
