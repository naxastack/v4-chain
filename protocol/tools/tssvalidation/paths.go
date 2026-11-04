package tssvalidation

// demoPaths preserves the original three paths and extends actual receiving
// and spending to ten independently derived, nonhardened addresses.
func demoPaths() [][]uint32 {
	paths := [][]uint32{{0, 0}, {0, 1}, {1, 7}}
	for i := uint32(2); i <= 8; i++ {
		paths = append(paths, []uint32{0, i})
	}
	return paths
}
