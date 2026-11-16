//go:build !linux

package noderuntime

import "github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"

func checkMigrationQuota(string, string, string, uint64) error { return storagebudget.ErrBudget }
