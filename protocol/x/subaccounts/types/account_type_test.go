package types_test

import (
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
)

func TestValidateBusinessAccountType(t *testing.T) {
	tests := []struct {
		name        string
		accountType types.AccountType
		wantErr     error
	}{
		{name: "spot", accountType: types.AccountType_ACCOUNT_TYPE_SPOT},
		{name: "unspecified", accountType: types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, wantErr: types.ErrInvalidAccountType},
		{name: "perpetual", accountType: types.AccountType_ACCOUNT_TYPE_PERPETUAL, wantErr: types.ErrInvalidAccountType},
		{name: "reserved former funding", accountType: types.AccountType(3), wantErr: types.ErrInvalidAccountType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := types.ValidateBusinessAccountType(tt.accountType)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestValidateAccountTypeTransition(t *testing.T) {
	tests := []struct {
		name    string
		current types.AccountType
		next    types.AccountType
		wantErr error
	}{
		{name: "finalize perpetual", current: types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, next: types.AccountType_ACCOUNT_TYPE_PERPETUAL},
		{name: "finalize spot", current: types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, next: types.AccountType_ACCOUNT_TYPE_SPOT},
		{name: "same perpetual", current: types.AccountType_ACCOUNT_TYPE_PERPETUAL, next: types.AccountType_ACCOUNT_TYPE_PERPETUAL},
		{name: "reject spot to perpetual", current: types.AccountType_ACCOUNT_TYPE_SPOT, next: types.AccountType_ACCOUNT_TYPE_PERPETUAL, wantErr: types.ErrAccountTypeImmutable},
		{name: "reject reserved next type", current: types.AccountType_ACCOUNT_TYPE_SPOT, next: types.AccountType(3), wantErr: types.ErrInvalidAccountType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := types.ValidateAccountTypeTransition(tt.current, tt.next)
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}
