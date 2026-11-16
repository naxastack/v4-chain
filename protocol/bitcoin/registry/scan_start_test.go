package registry

import (
	"bytes"
	"errors"
	"testing"
)

func TestScanStartUsesSixAncestorBlocks(t *testing.T) {
	for _, h := range []uint32{0, 5, 6, 7, 100} {
		count := uint32(0)
		got, err := SelectScanStart(Point{Height: h, Hash: bytes.Repeat([]byte{1}, 32)}, func(p Point) (Point, error) {
			count++
			return Point{Height: p.Height - 1, Hash: bytes.Repeat([]byte{byte(p.Height)}, 32)}, nil
		})
		want := uint32(0)
		steps := h
		if h > 6 {
			want = h - 6
			steps = 6
		}
		if err != nil || got.Height != want || count != steps {
			t.Fatal(h, got, count, err)
		}
	}
}
func TestScanStartRejectsMissingAndInconsistentParent(t *testing.T) {
	tip := Point{Height: 7, Hash: bytes.Repeat([]byte{1}, 32)}
	missing := errors.New("missing parent")
	if _, err := SelectScanStart(tip, func(Point) (Point, error) { return Point{}, missing }); !errors.Is(err, missing) {
		t.Fatal(err)
	}
	if _, err := SelectScanStart(tip, func(p Point) (Point, error) { return p, nil }); err == nil {
		t.Fatal("non-decreasing parent accepted")
	}
	if _, err := SelectScanStart(Point{}, func(Point) (Point, error) { return tip, nil }); err == nil {
		t.Fatal("missing tip accepted")
	}
}
