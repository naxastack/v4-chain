package bankadapter

import (
	"bytes"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"testing"
)

func TestWithdrawalBankLockRefundAndSupply(t *testing.T) {
	ctx, bank, issuer, _ := adapterFixture(t)
	cfg := issuance.TestConfig()
	cfg.Enabled = true
	gen := cfg.Binding.Genesis
	txid := gen
	txid[0] ^= 1
	block := gen
	block[0] ^= 2
	owner := sdk.AccAddress(bytes.Repeat([]byte{42}, 20))
	p := issuance.Plan{Outpoint: classification.Outpoint{Genesis: gen, TxID: txid}, Recipient: owner.String(), AmountSat: 10000, Ref: evidence.Ref{Genesis: gen, TxID: txid, BlockHash: block}, RuleVersion: 1}
	cache, commit := ctx.CacheContext()
	_, e := issuance.Credit(writer{cache.KVStore(issuer.key)}, cfg, p, 1, func(_ kv.Writer, p issuance.Plan) error {
		if e := issuer.MintForCredit(cache, p); e != nil {
			return e
		}
		return issuer.SendCredit(cache, p)
	})
	if e != nil {
		t.Fatal(e)
	}
	commit()
	if e = issuer.LockWithdrawal(ctx, owner.String(), 3000); e != nil {
		t.Fatal(e)
	}
	if n, e := issuer.WithdrawalEscrowSat(ctx); e != nil || n != 3000 {
		t.Fatal(n, e)
	}
	if bank.GetBalance(ctx, owner, issuance.RestrictedDenom).Amount.Int64() != 7000 {
		t.Fatal("not locked")
	}
	if supply, _ := issuer.SupplySat(ctx); supply != 10000 {
		t.Fatal("lock changed supply")
	}
	if e = issuer.LockWithdrawal(ctx, owner.String(), 8000); e == nil {
		t.Fatal("insufficient balance accepted")
	}
	if e = issuer.RefundWithdrawal(ctx, owner.String(), 3000); e != nil {
		t.Fatal(e)
	}
	if bank.GetBalance(ctx, owner, issuance.RestrictedDenom).Amount.Int64() != 10000 {
		t.Fatal("not refunded")
	}
	if supply, _ := issuer.SupplySat(ctx); supply != 10000 {
		t.Fatal("refund changed supply")
	}
	if issuer.RefundWithdrawal(ctx, owner.String(), 1) == nil {
		t.Fatal("empty escrow refunded")
	}
	if issuer.LockWithdrawal(ctx, owner.String(), 0) == nil {
		t.Fatal("zero lock")
	}
}
