//go:build linux

package storagebudget

import "testing"

func TestCapacityFailsClosed(t *testing.T) {
	for _, c := range []struct {
		size                       int64
		blocks, free, max, reserve uint64
		ok                         bool
	}{
		{4096, 256, 256, 1 << 20, 4096, true},
		{4096, 257, 257, 1 << 20, 4096, false},
		{4096, 256, 0, 1 << 20, 4096, false},
		{4096, 256, 1, 1 << 20, 4097, false},
		{4096, 256, 2, 1 << 20, 4097, true},
		{0, 1, 1, 1 << 20, 0, false},
		{4096, ^uint64(0), 1, 1 << 20, 0, false},
	} {
		if got := validCapacity(c.size, c.blocks, c.free, c.max, c.reserve); got != c.ok {
			t.Fatal(c, got)
		}
	}
	if Check("relative", 1<<30, 0) == nil {
		t.Fatal("relative storage admitted")
	}
	if Check(t.TempDir(), 1, 0) == nil {
		t.Fatal("unbounded filesystem admitted")
	}
}
