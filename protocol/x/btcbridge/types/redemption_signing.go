package types

import (
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

func (m MsgAuthorizeWithdrawal) ValidateBasic() error {
	if e := validSigner(m.Sender); e != nil {
		return e
	}
	if _, e := WithdrawalID(m.RequestId); e != nil {
		return e
	}
	_, e := WithdrawalID(m.PlanId)
	return e
}
func (m MsgStartWithdrawalSignAttempt) ValidateBasic() error {
	if e := validSigner(m.Sender); e != nil {
		return e
	}
	if _, e := WithdrawalID(m.PermitId); e != nil {
		return e
	}
	if len(m.Signers) < 2 || len(m.Signers) > 4 {
		return redemption.ErrInvalid
	}
	for i, s := range m.Signers {
		if s == 0 || s > 65535 || (i > 0 && s <= m.Signers[i-1]) {
			return redemption.ErrInvalid
		}
	}
	return nil
}
func (m MsgSubmitWithdrawalSignature) ValidateBasic() error {
	if e := validSigner(m.Sender); e != nil {
		return e
	}
	if _, e := WithdrawalID(m.PermitId); e != nil {
		return e
	}
	if len(m.SignedTx) == 0 || len(m.SignedTx) > 8192 {
		return redemption.ErrInvalid
	}
	return nil
}
func (m MsgSettleWithdrawalPayment) ValidateBasic() error {
	if e := validSigner(m.Sender); e != nil {
		return e
	}
	if _, e := WithdrawalID(m.PermitId); e != nil {
		return e
	}
	if len(m.RawTx) == 0 || len(m.RawTx) > 8192 || len(m.BlockHash) != 32 || len(m.MerkleSiblings) > evidence.MaxMerkleDepth || (len(m.MerkleSiblings) < 32 && uint64(m.TxIndex)>>uint(len(m.MerkleSiblings)) != 0) {
		return redemption.ErrInvalid
	}
	for _, sibling := range m.MerkleSiblings {
		if len(sibling) != 32 {
			return redemption.ErrInvalid
		}
	}
	return nil
}
