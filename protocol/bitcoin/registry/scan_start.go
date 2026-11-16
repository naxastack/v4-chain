package registry

// ScanLookbackDepth is a scanning overlap, never a credit gate.
const ScanLookbackDepth uint32 = 6

func SelectScanStart(tip Point, parent func(Point) (Point, error)) (Point, error) {
	if !validPoint(tip) || parent == nil {
		return Point{}, ErrEvidence
	}
	current := Point{Height: tip.Height, Hash: append([]byte(nil), tip.Hash...)}
	for n := uint32(0); n < ScanLookbackDepth && current.Height > 0; n++ {
		next, err := parent(current)
		if err != nil {
			return Point{}, err
		}
		if !validPoint(next) || next.Height != current.Height-1 {
			return Point{}, ErrEvidence
		}
		current = Point{Height: next.Height, Hash: append([]byte(nil), next.Hash...)}
	}
	return current, nil
}
