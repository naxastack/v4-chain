package outbox

import (
	"bytes"
	"encoding/json"
)

// CheckWorkFrom audits an exact previously staged item inside an existing
// consistent transaction. A producer cursor is not sufficient evidence that
// its queue entry/identity still exists. It reports invalidation, not success.
func CheckWorkFrom(r interface{ Get([]byte) ([]byte, error) }, account string, item Item) (bool, error) {
	if !valid(item) {
		return false, ErrState
	}
	m, e := loadMeta(r, account)
	if e != nil {
		return false, e
	}
	raw, e := r.Get(identityKey(item))
	if e != nil {
		return false, e
	}
	if raw == nil {
		return false, ErrState
	}
	var n uint64
	if e = decode(raw, &n); e != nil {
		return false, e
	}
	if n >= m.Tail {
		return false, ErrState
	}
	work, e := loadEntry(r, n)
	if e != nil {
		return false, e
	}
	a, _ := json.Marshal(work.Item)
	b, _ := json.Marshal(item)
	if !bytes.Equal(a, b) {
		return false, ErrState
	}
	return work.Invalidated, nil
}
