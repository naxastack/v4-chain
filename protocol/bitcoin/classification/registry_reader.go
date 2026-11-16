package classification

import (
	"github.com/btcsuite/btcd/wire"
)

// RegistryReader is a pinned, authenticated registry view, not an RPC assertion.
// Complete covers the entire approved control domain, including pending and old
// addresses. A DB failure must be returned, never represented as a cache miss.
type RegistryReader interface {
	Complete() (bool, error)
	Lookup(script []byte) (Binding, bool, error)
	Controlled(script []byte) (bool, error)
}

// ClassifyWithRegistry reads only the scripts relevant to this transaction.
// Header selection, confirmations, known spends and issuance remain independent
// host-validated inputs. A registry hit never caches eligibility for issuance.
func ClassifyWithRegistry(tx *wire.MsgTx, c Context, r RegistryReader) (Result, error) {
	if r == nil {
		return Result{}, ErrState
	}
	if err := validateTx(tx, c.Limits); err != nil {
		return Result{}, err
	}
	// Reject malformed non-registry material before performing any DB work.
	c.Registry = RegistrySnapshot{}
	if err := c.validate(); err != nil {
		return Result{}, err
	}
	complete, err := r.Complete()
	if err != nil {
		return Result{}, err
	}
	c.Registry.Complete = complete
	seen := make(map[string]bool, len(c.Inputs)+len(tx.TxOut))
	read := func(script []byte) error {
		if seen[string(script)] {
			return nil
		}
		seen[string(script)] = true
		b, found, err := r.Lookup(script)
		if err != nil {
			return err
		}
		if found {
			if string(b.Script) != string(script) {
				return ErrState
			}
			c.Registry.Bindings = append(c.Registry.Bindings, b)
		}
		controlled, err := r.Controlled(script)
		if err != nil {
			return err
		}
		if found && !controlled {
			return ErrState
		}
		if controlled {
			c.Registry.ControlScripts = append(c.Registry.ControlScripts, script)
		}
		return nil
	}
	for _, in := range c.Inputs {
		if err = read(in.Script); err != nil {
			return Result{}, err
		}
	}
	for _, out := range tx.TxOut {
		if err = read(out.PkScript); err != nil {
			return Result{}, err
		}
	}
	return ClassifyTransaction(tx, c)
}

// SliceReader preserves the legacy full-snapshot contract for differential tests
// and existing hosts; new committed-state hosts should implement RegistryReader.
type SliceReader struct{ Snapshot RegistrySnapshot }

func (r SliceReader) Complete() (bool, error) {
	if err := validateRegistrySnapshot(r.Snapshot); err != nil {
		return false, err
	}
	return r.Snapshot.Complete, nil
}
func (r SliceReader) Lookup(script []byte) (Binding, bool, error) {
	for _, b := range r.Snapshot.Bindings {
		if string(b.Script) == string(script) {
			return b, true, nil
		}
	}
	return Binding{}, false, nil
}
func (r SliceReader) Controlled(script []byte) (bool, error) {
	return isControlled(script, r.Snapshot), nil
}
