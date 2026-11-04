package evidence

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestStoreRejectsZeroByteAccountingBeforeDuplicate(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	limits := Limits{4, 1 << 20, 4}
	m := memoryImage{}
	if _, e = StoreCandidate(m, c, limits); e != nil {
		t.Fatal(e)
	}
	var meta metadata
	_ = decode(m[string(metaKey)], &meta)
	meta.Bytes = 0
	m[string(metaKey)], _ = json.Marshal(meta)
	if _, e = StoreCandidate(m, c, limits); !errors.Is(e, ErrState) {
		t.Fatal("zero accounting accepted", e)
	}
}
