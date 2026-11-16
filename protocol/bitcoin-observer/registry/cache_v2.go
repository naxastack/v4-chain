package registry

import (
	"bytes"
	"container/list"
	"context"
	"sync"
	"unsafe"
)

const MaxAddressCacheEntries = 64
const MaxAddressCacheBytes = 1 << 20

type scriptCacheEntry struct {
	key     string
	address Address
	kind    byte
	size    uint64
}

// CachedReader owns a positive-only, bounded LRU for one immutable content view.
// Cache misses and DB errors remain distinct. Calls/close are serialized, so a
// reader is never closed while a cache miss is using its DB snapshot.
type CachedReader struct {
	mu             sync.Mutex
	source         RegistryScriptReader
	ref            SnapshotRefV2
	id             [32]byte
	entries        map[string]*list.Element
	lru            list.List
	maxEntries     int
	maxBytes, used uint64
	closed         bool
	closeErr       error
}

func NewCachedReader(source RegistryScriptReader, maxEntries int, maxBytes uint64) (*CachedReader, error) {
	if source == nil || maxEntries < 1 || maxEntries > MaxAddressCacheEntries || maxBytes == 0 || maxBytes > MaxAddressCacheBytes {
		return nil, ErrSnapshot
	}
	ref := cloneRefV2(source.Ref())
	id, e := ref.ContentViewID()
	if e != nil {
		return nil, e
	}
	return &CachedReader{source: source, ref: ref, id: id, entries: make(map[string]*list.Element), maxEntries: maxEntries, maxBytes: maxBytes}, nil
}
func cloneAddress(a Address) Address {
	a.Script = bytes.Clone(a.Script)
	a.ScanStartBlock.Hash = bytes.Clone(a.ScanStartBlock.Hash)
	return a
}
func (c *CachedReader) Ref() SnapshotRefV2 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cloneRefV2(c.ref)
}
func (c *CachedReader) cacheKey(kind byte, script []byte) string {
	return string(c.id[:]) + string([]byte{kind}) + string(script)
}
func (c *CachedReader) add(key string, kind byte, a Address) {
	// Include key/value backing data, list/map entry structures and conservative
	// allocation/map overhead; the entry count is an independent hard bound.
	size := uint64(unsafe.Sizeof(scriptCacheEntry{}) + unsafe.Sizeof(list.Element{}) + 128 + uintptr(len(key)+len(a.Script)+len(a.ScanStartBlock.Hash)+len(a.Recipient)+len(a.LegacyRecipient)+len(a.Status)))
	if size > c.maxBytes {
		return
	}
	for len(c.entries) >= c.maxEntries || c.used+size > c.maxBytes {
		e := c.lru.Back()
		if e == nil {
			return
		}
		v := e.Value.(*scriptCacheEntry)
		delete(c.entries, v.key)
		c.used -= v.size
		c.lru.Remove(e)
	}
	v := &scriptCacheEntry{key: key, address: cloneAddress(a), kind: kind, size: size}
	c.entries[key] = c.lru.PushFront(v)
	c.used += size
}
func (c *CachedReader) Lookup(ctx context.Context, script []byte) (Address, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return Address{}, false, e
	}
	if c.closed || len(script) > 10000 {
		return Address{}, false, ErrSnapshot
	}
	key := c.cacheKey(1, script)
	if e := c.entries[key]; e != nil {
		c.lru.MoveToFront(e)
		return cloneAddress(e.Value.(*scriptCacheEntry).address), true, nil
	}
	a, found, e := c.source.Lookup(ctx, script)
	if e != nil {
		return Address{}, false, e
	}
	if found {
		if !bytes.Equal(a.Script, script) {
			return Address{}, false, ErrSnapshot
		}
		c.add(key, 1, a)
	}
	return cloneAddress(a), found, nil
}
func (c *CachedReader) Controlled(ctx context.Context, script []byte) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return false, e
	}
	if c.closed || len(script) > 10000 {
		return false, ErrSnapshot
	}
	key := c.cacheKey(2, script)
	if e := c.entries[key]; e != nil {
		c.lru.MoveToFront(e)
		return true, nil
	}
	yes, e := c.source.Controlled(ctx, script)
	if e != nil {
		return false, e
	}
	if yes {
		c.add(key, 2, Address{})
	}
	return yes, nil
}
func (c *CachedReader) CacheUsage() (int, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.used
}
func (c *CachedReader) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return c.closeErr
	}
	c.closed = true
	c.closeErr = c.source.Close()
	c.source = nil
	clear(c.entries)
	c.lru.Init()
	c.used = 0
	return c.closeErr
}

// RefreshLocator retains positive cache entries only for identical registry
// content. It updates the verified locator/tip, never a credit/finality verdict.
// The caller must authenticate this new committed reference before calling.
func (c *CachedReader) RefreshLocator(ref SnapshotRefV2) error {
	id, e := ref.ContentViewID()
	if e != nil {
		return e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || id != c.id || ref.Height < c.ref.Height {
		return ErrSnapshot
	}
	c.ref = cloneRefV2(ref)
	return nil
}
