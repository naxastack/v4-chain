// Package bitcoinregtest owns isolated Bitcoin Core validation processes.
// Lifecycle and integer RPC handling are reused from the repository's D17 tool.
package bitcoinregtest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
)

const maxMoney = bitcoin.MaxMoney

var ErrResourceBudget = tss.ErrResource

type Options = RegtestOptions
type Core = ownedCore
type RPC interface {
	Call(context.Context, string, []string, any) error
}
type CallRecord struct {
	Method    string
	Arguments []string
	ExitCode  int
}

const MinFreeBytes uint64 = 15 << 30
const MaxCoreBytes int64 = 2 << 30

var pinnedHashes = map[string]string{
	"bitcoind":    "c2e73c31a0b371bd0721bc8bb6d199736fa1f3d2bb45edb7c8056eab3cec168a",
	"bitcoin-cli": "cbf9e57b8aa71f337bd790e8a6a3eac8739da00e476e0c0b646961599ee3b936",
}

func CheckBudget(dir string) (int64, error) {
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) != nil || fs.Bavail*uint64(fs.Bsize) < MinFreeBytes {
		return 0, ErrResourceBudget
	}
	var size int64
	count := 0
	e := filepath.WalkDir(dir, func(_ string, d os.DirEntry, e error) error {
		if e != nil {
			return ErrRegtestConfig
		}
		count++
		if count > 20000 || d.Type()&os.ModeSymlink != 0 {
			return ErrResourceBudget
		}
		if !d.IsDir() {
			s, e := d.Info()
			if e != nil {
				return e
			}
			size += s.Size()
			if size > MaxCoreBytes {
				return ErrResourceBudget
			}
		}
		return nil
	})
	return size, e
}
func ValidateEnvironment(o Options) error {
	if e := validateRegtestOptions(o); e != nil {
		return e
	}
	if _, e := CheckBudget(o.StateDir); e != nil {
		return e
	}
	for name, want := range pinnedHashes {
		f, e := os.Open(filepath.Join(o.CoreBin, name))
		if e != nil {
			return ErrRegtestConfig
		}
		h := sha256.New()
		_, e = io.Copy(h, f)
		ce := f.Close()
		if e != nil || ce != nil || fmt.Sprintf("%x", h.Sum(nil)) != want {
			return ErrRegtestConfig
		}
	}
	return nil
}
func StartOwnedCore(ctx context.Context, o Options) (*Core, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := ValidateEnvironment(o); e != nil {
		return nil, e
	}
	return startCore(ctx, o)
}
func (c *ownedCore) Client() CLIClient { return c.client }
func (c *ownedCore) PID() int          { return c.cmd.Process.Pid }
func (c *ownedCore) RunID() string     { return c.runID }
func (c *ownedCore) ExitCode() int {
	select {
	case <-c.done:
		if c.cmd.ProcessState != nil {
			return c.cmd.ProcessState.ExitCode()
		}
	default:
	}
	return -1
}

// BudgetRPC checks observed space at every call boundary, never blocking the
// separate, raw owned-Core cleanup client. This is not a filesystem quota.
type BudgetRPC struct {
	Client   CLIClient
	MaxBytes int64
	Check    func() error
}

func (c *BudgetRPC) Call(ctx context.Context, m string, a []string, out any) error {
	check := func() error {
		if c.Check != nil {
			if e := c.Check(); e != nil {
				return e
			}
		}
		n, e := CheckBudget(c.Client.StateDir)
		if n > c.MaxBytes {
			c.MaxBytes = n
		}
		return e
	}
	if e := check(); e != nil {
		return e
	}
	e := c.Client.Call(ctx, m, a, out)
	if e != nil {
		return e
	}
	return check()
}
