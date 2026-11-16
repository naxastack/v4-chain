//go:build linux

package noderuntime

import (
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
	"os"
	"path/filepath"
	"syscall"
)

func checkMigrationQuota(root, source, target string, reserve uint64) error {
	if e := storagebudget.Check(root, 1<<30, reserve); e != nil {
		return e
	}
	base, e := os.Stat(root)
	if e != nil {
		return e
	}
	device := base.Sys().(*syscall.Stat_t).Dev
	for _, path := range []string{source, target} {
		info, e := os.Stat(path)
		if os.IsNotExist(e) {
			info, e = os.Stat(filepath.Dir(path))
		}
		if e != nil {
			return e
		}
		if info.Sys().(*syscall.Stat_t).Dev != device {
			return storagebudget.ErrBudget
		}
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return storagebudget.ErrBudget
		}
		return nil
	})
}
