package registry

import (
	"errors"
	"fmt"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"math"
)

// Reserve one row and 256 bytes for the counter itself, including its key.
const registryCounterReserve = 256

var ErrLocalBudget = errors.New("local registry installation budget exceeded")

var registryUsageKey = []byte("registry/v2/usage")

type registryUsage struct{ Rows, Bytes, Pending uint64 }
type registryTx struct {
	tx     *store.Tx
	usage  registryUsage
	limits RegistryLimits
}

func readUsage(tx *store.Tx) (registryUsage, error) {
	b, e := tx.Get(registryUsageKey)
	if e != nil {
		return registryUsage{}, e
	}
	if b == nil {
		return registryUsage{}, nil
	}
	var u registryUsage
	e = decodeV2(b, &u)
	if e == nil && u.Pending > 16 {
		e = store.ErrCorrupt
	}
	return u, e
}
func (t *registryTx) Get(k []byte) ([]byte, error) { return t.tx.Get(k) }
func (t *registryTx) Put(k, v []byte) error {
	old, e := t.tx.Get(k)
	if e != nil {
		return e
	}
	rows, size := t.usage.Rows, t.usage.Bytes
	if old == nil {
		if rows == math.MaxUint64 || size > math.MaxUint64-uint64(len(k)) {
			return store.ErrCorrupt
		}
		rows++
		size += uint64(len(k))
	}
	if size < uint64(len(old)) {
		return store.ErrCorrupt
	}
	size -= uint64(len(old))
	if size > math.MaxUint64-uint64(len(v)) {
		return store.ErrCorrupt
	}
	size += uint64(len(v))
	if rows == math.MaxUint64 || size > math.MaxUint64-registryCounterReserve || rows+1 > t.effectiveLimits().MaxRows || size+registryCounterReserve > t.effectiveLimits().MaxBytes {
		return fmt.Errorf("%w: rows=%d bytes=%d limits=%+v: %w", ErrLocalBudget, rows, size, t.effectiveLimits(), store.ErrBudget)
	}
	if e = t.tx.Put(k, v); e != nil {
		return e
	}
	t.usage = registryUsage{Rows: rows, Bytes: size, Pending: t.usage.Pending}
	return nil
}
func (t *registryTx) Delete(k []byte) error {
	old, e := t.tx.Get(k)
	if e != nil {
		return e
	}
	if old == nil {
		return nil
	}
	n := uint64(len(k) + len(old))
	if t.usage.Rows == 0 || t.usage.Bytes < n {
		return store.ErrCorrupt
	}
	if e = t.tx.Delete(k); e != nil {
		return e
	}
	t.usage.Rows--
	t.usage.Bytes -= n
	return nil
}

// RegistryLimits apply only to this node's installed index, never consensus.
type RegistryLimits struct {
	MaxRows, MaxBytes uint64
	MaxPending        uint32
}

func DefaultRegistryLimits() RegistryLimits { return RegistryLimits{100000, 128 << 20, 16} }
func (l RegistryLimits) Validate() error {
	if l.MaxRows < 2 || l.MaxBytes < registryCounterReserve || l.MaxBytes > 1<<30 || l.MaxPending == 0 || l.MaxPending > 16 {
		return store.ErrConfig
	}
	return nil
}
func (t *registryTx) effectiveLimits() RegistryLimits {
	if t.limits == (RegistryLimits{}) {
		return DefaultRegistryLimits()
	}
	return t.limits
}
