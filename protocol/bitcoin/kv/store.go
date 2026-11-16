// Package kv defines the atomic storage port shared by Bitcoin core adapters.
package kv

// Reader returns owned byte slices. A missing key returns nil, nil. ForEach
// visits a stable prefix snapshot in bytewise key order; errors stop iteration.
type Reader interface {
	Get(key []byte) ([]byte, error)
	ForEach(prefix []byte, visit func(key, value []byte) error) error
}

// Writer stages mutations and supports read-your-writes. No mutation is durable
// until Store.Update returns nil. Empty values are forbidden (nil means absent).
type Writer interface {
	Get(key []byte) ([]byte, error)
	Put(key, value []byte) error
	Delete(key []byte) error
}

// Store serializes updates and provides a stable read snapshot. Callback errors
// discard every staged mutation. Callbacks must not re-enter the same Store.
// A backend I/O error with uncertain commit outcome requires reopening/recovery;
// implementations must not retry writes or silently repair corrupted state.
type Store interface {
	View(func(Reader) error) error
	Update(func(Writer) error) error
}

// OrderedReader is an optional snapshot-only capability. SeekLE returns the
// greatest key with prefix that is <= upper, or nil values when none exists.
// Returned bytes are owned. Implementations must seek, not enumerate a prefix.
// Writers must not expose this capability unless staged mutations are included.
type OrderedReader interface {
	Reader
	SeekLE(prefix, upper []byte) (key, value []byte, err error)
}
