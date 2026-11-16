package registry

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestT02BProtocolCapacityBoundary(t *testing.T) {
	const want uint32 = (1 << 31) - 65536
	if MaxDerivedAllocations != want {
		t.Fatalf("capacity: got %d want %d", MaxDerivedAllocations, want)
	}
	if MaxPublicRevisions != 2*uint64(want)+128 {
		t.Fatalf("revision capacity: %d", MaxPublicRevisions)
	}
}
func TestT02BNoOperatorAllocationQuota(t *testing.T) {
	if _, exists := reflect.TypeOf(AddressPolicy{}).FieldByName("MaxAllocations"); exists {
		t.Fatal("operator quota remains in address policy")
	}
}

func TestT02BAllocationCountsAndOverflow(t *testing.T) {
	c := AddressCounts{Requests: uint64(MaxDerivedAllocations) - 1, NextIndex: uint64(MaxDerivedAllocations) - 1, Controls: uint64(MaxDerivedAllocations) - 1, Revisions: uint64(MaxDerivedAllocations) - 1}
	if e := CanAllocateAddress(c); e != nil {
		t.Fatal(e)
	}
	c.Requests++
	c.NextIndex++
	c.Controls++
	c.Revisions++
	if e := CanAllocateAddress(c); !errors.Is(e, ErrCapacity) {
		t.Fatal(e)
	}
	c.Requests++
	c.NextIndex++
	c.Controls++
	c.Revisions++
	if e := ValidateAddressCounts(c); e == nil {
		t.Fatal("C+1 accepted")
	}
	c.LegacyEntries = math.MaxUint64
	if e := ValidateAddressCounts(c); e == nil {
		t.Fatal("overflow accepted")
	}
	if _, e := checkedAdd(math.MaxUint64, 1); e == nil {
		t.Fatal("addition wrapped")
	}
	if _, e := checkedMul(math.MaxUint64, 2); e == nil {
		t.Fatal("multiplication wrapped")
	}
}
