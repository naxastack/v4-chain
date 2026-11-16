package registry

import "math"

// AddressCounts contains public counters only; high-boundary tests need no giant DB.
type AddressCounts struct {
	Requests, Registrations, LegacyEntries, LegacyControls, LegacyRegistrations uint64
	NextIndex, Revisions, Controls                                              uint64
}

func addressCounts(m addressMetadata) AddressCounts {
	return AddressCounts{m.NextRequest, m.Registrations, m.LegacyEntries, m.LegacyControls, m.LegacyRegistrations, m.NextIndex, m.Revision, m.ControlCount}
}
func checkedAdd(a, b uint64) (uint64, error) {
	if a > math.MaxUint64-b {
		return 0, ErrCapacity
	}
	return a + b, nil
}
func checkedMul(a, b uint64) (uint64, error) {
	if a != 0 && b > math.MaxUint64/a {
		return 0, ErrCapacity
	}
	return a * b, nil
}
func ValidateAddressCounts(c AddressCounts) error {
	total, e := checkedAdd(c.Requests, c.LegacyEntries)
	if e != nil || total > uint64(MaxDerivedAllocations) || c.Registrations > c.Requests || c.LegacyControls > MaxLegacyControlScripts || c.LegacyRegistrations > c.LegacyEntries {
		return ErrState
	}
	controls, e := checkedAdd(c.Requests, c.LegacyControls)
	if e != nil || controls != c.Controls {
		return ErrState
	}
	registrations, e := checkedAdd(c.Registrations, c.LegacyRegistrations)
	if e != nil {
		return ErrState
	}
	revisions, e := checkedAdd(controls, registrations)
	if e != nil || revisions != c.Revisions || revisions > MaxPublicRevisions {
		return ErrState
	}
	attempts, e := checkedMul(c.Requests, MaxDerivationAttempts)
	if e != nil || c.NextIndex < c.Requests || c.NextIndex > attempts || c.NextIndex > 1<<31 {
		return ErrState
	}
	return nil
}
func CanAllocateAddress(c AddressCounts) error {
	if e := ValidateAddressCounts(c); e != nil {
		return e
	}
	n, _ := checkedAdd(c.Requests, c.LegacyEntries)
	if n >= uint64(MaxDerivedAllocations) {
		return ErrCapacity
	}
	return nil
}
func addressRows(m addressMetadata) (uint64, error) {
	total := uint64(1)
	for _, term := range [][2]uint64{{3, m.NextRequest}, {1, m.NextIndex}, {2, m.Registrations}, {2, m.Revision}, {1, m.PolicyVersion}, {1, m.SafetyStateVersion}, {1, m.LegacyEntries}, {1, m.LegacyControls}, {2, m.LegacyRegistrations}} {
		n, e := checkedMul(term[0], term[1])
		if e != nil {
			return 0, e
		}
		total, e = checkedAdd(total, n)
		if e != nil {
			return 0, e
		}
	}
	return total, nil
}
