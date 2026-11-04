//go:build !linux

package storagebudget

import "errors"

var ErrBudget = errors.New("bounded storage proof requires Linux")

func Check(string, uint64, uint64) error { return ErrBudget }
