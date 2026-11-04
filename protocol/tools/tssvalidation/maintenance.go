package tssvalidation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sort"

	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

var errNoShareChange = errors.New("refresh did not update public shares")

func sameIDs(a, b []party.ID) bool {
	a = append([]party.ID(nil), a...)
	b = append([]party.ID(nil), b...)
	sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
	sort.Slice(b, func(i, j int) bool { return b[i] < b[j] })
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func refreshMetadata(f *Fixture, ids []party.ID) []byte {
	b := []byte("naxa-maintenance-v1/regtest/bip32-public/p2tr-keypath")
	b = append(b, f.root.Point[:]...)
	b = append(b, f.root.ChainCode[:]...)
	var epoch [8]byte
	binary.BigEndian.PutUint64(epoch[:], f.epoch)
	b = append(b, epoch[:]...)
	binary.BigEndian.PutUint64(epoch[:], f.epoch+1)
	b = append(b, epoch[:]...)
	b = append(b, 2)
	for _, set := range [][]party.ID{f.IDs(), ids} {
		ordered := append([]party.ID(nil), set...)
		sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
		b = append(b, byte(len(ordered)))
		for _, id := range ordered {
			b = append(b, byte(len(id)))
			b = append(b, []byte(id)...)
		}
	}
	return b
}
func validateMaintained(ctx context.Context, old, next *Fixture, ids []party.ID) error {
	if validateFixture(old) != nil || validateFixture(next) != nil || old.epoch == ^uint64(0) || next.epoch != old.epoch+1 || next.root != old.root || !sameIDs(next.IDs(), ids) {
		return errInvalid
	}
	for _, path := range [][]uint32{{0, 0}, {0, 1}, {1, 7}} {
		before, e := DerivePath(old.root, path)
		if e != nil {
			return e
		}
		after, e := DerivePath(next.root, path)
		if e != nil {
			return e
		}
		if before.Leaf != after.Leaf || len(before.Steps) != len(after.Steps) {
			return errInvalid
		}
		for i := range before.Steps {
			if before.Steps[i] != after.Steps[i] {
				return errInvalid
			}
		}
		a, e := BuildOutput(before)
		if e != nil {
			return e
		}
		b, e := BuildOutput(after)
		if e != nil {
			return e
		}
		if a.Key != b.Key || a.Tweak != b.Tweak || a.InternalOdd != b.InternalOdd || a.OutputOdd != b.OutputOdd || a.Address != b.Address || !bytes.Equal(a.Script, b.Script) {
			return errInvalid
		}
		signers, e := PrepareSigners(next, after, b)
		if e != nil {
			return e
		}
		members := next.IDs()
		msg := sha256.Sum256([]byte("naxa maintenance candidate self-check"))
		for i := 0; i < len(members); i++ {
			for j := i + 1; j < len(members); j++ {
				if _, e := RunThresholdSign(ctx, signers, []party.ID{members[i], members[j]}, msg); e != nil {
					return e
				}
			}
		}
	}
	return ctx.Err()
}

// ValidateRefreshResult validates a candidate, never activates or mutates it.
// expectedIDs may be the full set or a qualified old helper subset.
func ValidateRefreshResult(ctx context.Context, old, next *Fixture, expectedIDs []party.ID) error {
	if validateFixture(old) != nil || validateFixture(next) != nil || !sameIDs(next.IDs(), expectedIDs) {
		return errInvalid
	}
	changed := false
	for _, id := range expectedIDs {
		if old.configs[id] == nil {
			return errInvalid
		}
		if !pointCopy(old.configs[id].VerificationShares.Points[id]).Equal(pointCopy(next.configs[id].VerificationShares.Points[id])) {
			changed = true
		}
	}
	if !changed {
		return errNoShareChange
	}
	return validateMaintained(ctx, old, next, expectedIDs)
}
func ValidateReshareResult(ctx context.Context, old, next *Fixture, targets []party.ID) error {
	if ValidatePartyIDs(targets) != nil || len(targets) < 3 || len(targets) > 4 {
		return errInvalid
	}
	return validateMaintained(ctx, old, next, targets)
}

type refreshHooks struct {
	drive  driveOptions
	result func(*Fixture) error
}

func normalizeRefreshCandidate(f *Fixture, ids []party.ID, results map[party.ID]interface{}) (*Fixture, error) {
	if validateFixture(f) != nil || len(results) != len(ids) || f.epoch == ^uint64(0) {
		return nil, errInvalid
	}
	next := &Fixture{configs: map[party.ID]*frost.Config{}, root: f.root, epoch: f.epoch + 1}
	for _, id := range ids {
		c, ok := results[id].(*frost.Config)
		if !ok || c == nil || c.ID != id || c.Threshold != 1 || c.PrivateShare == nil || c.PublicKey == nil || c.VerificationShares == nil {
			return nil, errSession
		}
		if len(c.ChainKey) != 0 && !bytes.Equal(c.ChainKey, f.root.ChainCode[:]) {
			return nil, errInvalid
		}
		exact := map[party.ID]curve.Point{}
		for _, k := range ids {
			p := c.VerificationShares.Points[k]
			if p == nil {
				return nil, errInvalid
			}
			exact[k] = pointCopy(p)
		}
		next.configs[id] = &frost.Config{ID: c.ID, Threshold: c.Threshold, PrivateShare: scalarCopy(c.PrivateShare), PublicKey: pointCopy(c.PublicKey), ChainKey: bytes.Clone(f.root.ChainCode[:]), VerificationShares: party.NewPointMap(exact)}
	}
	return next, nil
}
func refreshSubsetWithHooks(ctx context.Context, f *Fixture, ids []party.ID, hooks refreshHooks) (*Fixture, error) {
	if validateFixture(f) != nil || ValidatePartyIDs(ids) != nil || f.epoch == ^uint64(0) {
		return nil, errInvalid
	}
	for _, id := range ids {
		if f.configs[id] == nil {
			return nil, errInvalid
		}
	}
	for attempt := 0; attempt < 3; attempt++ {
		starts := map[party.ID]protocol.StartFunc{}
		for _, id := range ids {
			starts[id] = frost.Refresh(cloneConfig(f.configs[id]), ids)
		}
		binding, e := sessionBinding("naxa-demo-refresh-v1", refreshMetadata(f, ids))
		if e != nil {
			return nil, e
		}
		r, e := drive(ctx, ids, starts, binding, hooks.drive)
		if e != nil {
			return nil, e
		}
		// The fixed SDK omits ChainKey. Normalize only this known omission;
		// reject inconsistent nonempty values and never mutate raw result objects.
		next, e := normalizeRefreshCandidate(f, ids, r)
		if e != nil {
			return nil, e
		}
		if hooks.result != nil {
			if e := hooks.result(next); e != nil {
				return nil, e
			}
		}
		e = ValidateRefreshResult(ctx, f, next, ids)
		if errors.Is(e, errNoShareChange) {
			continue
		}
		if e != nil {
			return nil, e
		}
		return next, nil
	}
	return nil, errNoShareChange
}
