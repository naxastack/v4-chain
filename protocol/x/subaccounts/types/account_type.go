package types

// IsBusinessAccountType reports whether the account type is a business subaccount
// type that participates in typed transfer / indexer business paths.
func (accountType AccountType) IsBusinessAccountType() bool {
	return accountType == AccountType_ACCOUNT_TYPE_SPOT
}

// ValidateBusinessAccountType validates an account type for explicit creation.
// Only SPOT may be created.
func ValidateBusinessAccountType(accountType AccountType) error {
	if accountType != AccountType_ACCOUNT_TYPE_SPOT {
		return ErrInvalidAccountType
	}
	return nil
}

// ValidateAccountTypeTransition validates a persisted account type transition.
// UNSPECIFIED is reserved for an untyped in-memory account and may be finalized once.
func ValidateAccountTypeTransition(current AccountType, next AccountType) error {
	if next != AccountType_ACCOUNT_TYPE_UNSPECIFIED &&
		next != AccountType_ACCOUNT_TYPE_PERPETUAL &&
		next != AccountType_ACCOUNT_TYPE_SPOT {
		return ErrInvalidAccountType
	}
	if current != AccountType_ACCOUNT_TYPE_UNSPECIFIED && current != next {
		return ErrAccountTypeImmutable
	}
	return nil
}
