// Package admission makes local-only BTC proposal decisions without SDK or IO.
package admission

import (
	"errors"
	"time"
)

type Hash [32]byte
type AcceptedView struct {
	ChainID                  string
	Genesis, TipHash, ViewID Hash
	Rule                     uint32
	TipHeight                uint64
}
type Ref struct {
	Genesis, Block, TxID Hash
	Index                uint32
}
type Need struct {
	Ref    Ref
	Digest Hash
	Size   uint32
}
type Binding struct {
	Need
	ActualIndex, TxCount uint32
}
type Lifecycle struct {
	Enabled, Running, Closed bool
	Generation               uint64
}
type Policy struct{ MaxAge time.Duration }

func DefaultPolicy() Policy { return Policy{MaxAge: 10 * time.Second} }

type Reason string

const (
	Ready             Reason = "Ready"
	Disabled          Reason = "BTCDisabled"
	NotRunning        Reason = "LocalNotRunning"
	GenerationChanged Reason = "LocalGenerationChanged"
	Stale             Reason = "LocalStale"
	NotReady          Reason = "LocalNotReady"
	ViewMismatch      Reason = "LocalViewMismatch"
	DataMissing       Reason = "LocalDataMissing"
	ContentMismatch   Reason = "LocalContentMismatch"
	BudgetExceeded    Reason = "BTCBudgetExceeded"
	InvalidPolicy     Reason = "InvalidLocalPolicy"
)

// Snapshot is immutable after construction. No caller-owned map or slice escapes.
type Snapshot struct {
	sequence, generation uint64
	view                 AcceptedView
	sampled              time.Time
	bindings             map[Ref]Binding
}

func NewSnapshot(sequence, generation uint64, view AcceptedView, sampled time.Time, bindings []Binding) (*Snapshot, error) {
	if sequence == 0 || generation == 0 || sampled.IsZero() || len(bindings) > 4096 || len(view.ChainID) > 128 {
		return nil, errors.New("invalid admission snapshot")
	}
	s := &Snapshot{sequence: sequence, generation: generation, view: view, sampled: sampled, bindings: make(map[Ref]Binding, len(bindings))}
	for _, b := range bindings {
		if b.Size < 10 || b.Size > 100*1024 || b.ActualIndex >= b.TxCount || b.ActualIndex != b.Ref.Index || b.Ref.Genesis != view.Genesis {
			return nil, errors.New("invalid actual transaction binding")
		}
		if _, ok := s.bindings[b.Ref]; ok {
			return nil, errors.New("duplicate transaction binding")
		}
		s.bindings[b.Ref] = b
	}
	return s, nil
}

// Check never reads disk, waits on workers, or grants chain-level qualification.
func Check(s *Snapshot, life Lifecycle, view AcceptedView, needs []Need, now time.Time, p Policy) Reason {
	if len(needs) == 0 {
		return Ready
	}
	if len(needs) > 128 {
		return BudgetExceeded
	}
	if p.MaxAge <= 0 || p.MaxAge > 10*time.Second {
		return InvalidPolicy
	}
	if !life.Enabled {
		return Disabled
	}
	if !life.Running || life.Closed {
		return NotRunning
	}
	if s == nil {
		return NotReady
	}
	if s.generation != life.Generation {
		return GenerationChanged
	}
	age := now.Sub(s.sampled)
	if age < 0 || age > p.MaxAge {
		return Stale
	}
	if s.view != view {
		return ViewMismatch
	}
	blocks := make(map[Hash]struct{}, 8)
	for _, n := range needs {
		blocks[n.Ref.Block] = struct{}{}
		if len(blocks) > 8 {
			return BudgetExceeded
		}
		b, ok := s.bindings[n.Ref]
		if !ok {
			return DataMissing
		}
		if b.Digest != n.Digest || b.Size != n.Size || b.ActualIndex != n.Ref.Index {
			return ContentMismatch
		}
	}
	return Ready
}
