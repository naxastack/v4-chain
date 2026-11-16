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

// CheckWorkSequenceFrom also returns the durable sequence selected by the
// immutable item identity. It is used to audit producer archive references.
func CheckWorkSequenceFrom(r interface{ Get([]byte) ([]byte, error) }, account string, item Item) (uint64, bool, error) {
	invalid, e := CheckWorkFrom(r, account, item)
	if e != nil {
		return 0, false, e
	}
	raw, e := r.Get(identityKey(item))
	if e != nil {
		return 0, false, e
	}
	var sequence uint64
	if e = decode(raw, &sequence); e != nil {
		return 0, false, e
	}
	return sequence, invalid, nil
}
