package registry

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

// RequestDerived reserves a permanent account/path/script binding atomically.
// SDK callers wrap this and optional FinalizeDerived in one CacheContext.
func RequestDerived(s kv.Store, chain string, owner []byte, at Block, root AddressRoot, d PublicDeriver) (out *DerivedBinding, err error) {
	if !validRecipient(owner) || !validBlock(at) || d == nil {
		return nil, ErrEvidence
	}
	err = s.Update(func(w kv.Writer) error {
		m, e := readAddressMeta(w)
		if e != nil {
			return e
		}
		if chain != m.Policy.ChainID {
			return ErrEvidence
		}
		out, e = readDerived(w, owner)
		if e != nil || out != nil {
			return e
		}
		if e = validateActiveRoot(m, root); e != nil {
			return e
		}
		if CanAllocateAddress(addressCounts(m)) != nil {
			return ErrCapacity
		}
		old, e := w.Get(addressKey("legacy-entry", owner))
		if e != nil {
			return e
		}
		if old != nil {
			return ErrConflict
		}
		start := m.NextIndex
		for i := start; i < 1<<31 && i-start < MaxDerivationAttempts; i++ {
			script, e := d.Derive(root, []uint32{m.Policy.Branch, uint32(i)})
			if errors.Is(e, ErrInvalidIndexCandidate) {
				continue
			}
			if e != nil {
				return e
			}
			if len(script) != 34 || script[0] != 0x51 || script[1] != 32 {
				return ErrEvidence
			}
			for _, k := range [][]byte{addressSequenceKey("allocated-index", i), addressKey("controlled-script", script)} {
				b, e := w.Get(k)
				if e != nil {
					return e
				}
				if b != nil {
					return ErrConflict
				}
			}
			out = &DerivedBinding{Format: 2, ChainID: chain, Network: m.Policy.Network, Genesis: m.Policy.Genesis, Recipient: owner, RequestID: m.LegacyIDReserve + m.NextRequest + 1, AllocationIndex: i, Path: []uint32{m.Policy.Branch, uint32(i)}, WalletID: root.WalletID, RootID: root.RootID, RootBindingDigest: rootBinding(m.Policy), GenerationRule: m.Policy.GenerationRule, InitialKeyEpoch: root.Epoch, Script: script, RequestedAt: at}
			for skipped := start; skipped < i; skipped++ {
				if e = w.Put(addressSequenceKey("skipped-index", skipped), []byte{1}); e != nil {
					return e
				}
			}
			if e = put(w, addressKey("account", owner), out); e != nil {
				return e
			}
			if e = w.Put(addressSequenceKey("request", out.RequestID), owner); e != nil {
				return e
			}
			if e = w.Put(addressSequenceKey("allocated-index", i), owner); e != nil {
				return e
			}
			if e = w.Put(addressKey("controlled-script", script), []byte{1}); e != nil {
				return e
			}
			m.NextIndex = i + 1
			m.NextRequest++
			m.ControlCount++
			return appendAddressRevision(w, &m, ControlAdded, script, nil)
		}
		return ErrDerivationBlocked
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FinalizeDerived accepts an authenticated public root and selected scan-start
// block from the host. The block is never a payment-height or validity gate.
// Ready/revision are transient host admission inputs, not persisted anchors.
func FinalizeDerived(s kv.Store, chain string, owner []byte, id uint64, at Block, root AddressRoot, d PublicDeriver, head *Point, revision uint64, ready bool) (out *DerivedBinding, err error) {
	if !validRecipient(owner) || id == 0 || !validBlock(at) || d == nil {
		return nil, ErrEvidence
	}
	err = s.Update(func(w kv.Writer) error {
		m, e := readAddressMeta(w)
		if e != nil {
			return e
		}
		if chain != m.Policy.ChainID {
			return ErrEvidence
		}
		out, e = readDerived(w, owner)
		if e != nil {
			return e
		}
		if out == nil || out.RequestID != id {
			return ErrEvidence
		}
		if out.Registration != nil {
			return nil
		}
		if e = validateActiveRoot(m, root); e != nil {
			return e
		}
		if !bytes.Equal(out.RootBindingDigest, rootBinding(m.Policy)) {
			return ErrConflict
		}
		script, e := d.Derive(root, out.Path)
		if e != nil {
			return e
		}
		if !bytes.Equal(script, out.Script) {
			return ErrConflict
		}
		if !ready || head == nil || !validPoint(*head) || revision == 0 {
			return ErrNotReady
		}
		if at.Height < out.RequestedAt.Height {
			return ErrEvidence
		}
		if m.Revision >= MaxPublicRevisions {
			return ErrCapacity
		}
		b, e := w.Get(addressKey("registered-script", out.Script))
		if e != nil {
			return e
		}
		if b != nil {
			return ErrConflict
		}
		m.Registrations++
		out.Registration = &Registration{ID: m.LegacyIDReserve + m.Registrations, ScanStartBlock: *head, RegisteredAt: at}
		if e = put(w, addressKey("account", owner), out); e != nil {
			return e
		}
		if e = w.Put(addressKey("registered-script", out.Script), owner); e != nil {
			return e
		}
		if e = w.Put(addressSequenceKey("registration", out.Registration.ID), owner); e != nil {
			return e
		}
		return appendAddressRevision(w, &m, AddressRegistered, out.Script, out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PauseAddressRegistry is a constant-size latch independent of event capacity.
// The host invokes it in the same committed transaction as its safety decision.
// Clearing requires a separate audited rebuild; ordinary retries cannot clear it.
func PauseAddressRegistry(s kv.Store) error {
	return s.Update(func(w kv.Writer) error {
		m, e := readAddressMeta(w)
		if e != nil {
			return e
		}
		if m.Paused {
			return nil
		}
		if m.SafetyStateVersion == ^uint64(0) {
			return ErrCapacity
		}
		m.Paused = true
		m.SafetyStateVersion++
		if e = addressRowCapacity(m, 0); e != nil {
			return e
		}
		if e = put(w, addressMetaKey(), m); e != nil {
			return e
		}
		return saveAddressManifest(w, m)
	})
}

func WalkDerived(s kv.Store, visit func(DerivedBinding) error) error {
	if visit == nil {
		return ErrEvidence
	}
	return s.View(func(r kv.Reader) error {
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		for id := uint64(1); id <= m.NextRequest; id++ {
			owner, e := r.Get(addressSequenceKey("request", m.LegacyIDReserve+id))
			if e != nil {
				return e
			}
			b, e := readDerived(r, owner)
			if e != nil {
				return e
			}
			if b == nil || b.RequestID != m.LegacyIDReserve+id {
				return ErrState
			}
			if e = visit(*b); e != nil {
				return e
			}
		}
		return nil
	})
}
