//go:build linux

// Package storagebudget verifies a kernel-enforced backing-filesystem bound.
// A startup directory-size check is not a runtime quota. This package does not
// mount filesystems, change host limits or start a service.
package storagebudget

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

var ErrBudget = errors.New("bounded storage unavailable")

func Check(root string, maximum, reserve uint64) error {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || maximum == 0 || reserve >= maximum {
		return ErrBudget
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || resolved != root {
		return ErrBudget
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ErrBudget
	}
	var fs syscall.Statfs_t
	if err = syscall.Statfs(root, &fs); err != nil {
		return errors.Join(ErrBudget, err)
	}
	if !validCapacity(fs.Bsize, fs.Blocks, fs.Bavail, maximum, reserve) {
		return ErrBudget
	}
	return nil
}

func validCapacity(blockSize int64, blocks, available, maximum, reserve uint64) bool {
	if blockSize <= 0 || blocks == 0 || maximum == 0 || reserve >= maximum || available > blocks {
		return false
	}
	unit := uint64(blockSize)
	// Division first avoids overflow from malicious/invalid filesystem metadata.
	return blocks <= maximum/unit && available >= reserve/unit+boolUint(reserve%unit != 0)
}
func boolUint(value bool) uint64 {
	if value {
		return 1
	}
	return 0
}
