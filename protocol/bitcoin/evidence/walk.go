package evidence

import (
	"bytes"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

// ForEachCandidate audits bounded historical candidates for an explicit host
// migration/import. It grants neither currentness nor actual-position authority.
func ForEachCandidate(r kv.Reader, h HeaderReader, cfg Config, limits Limits, visit func(Candidate) error) error {
	if e := cfg.Validate(); e != nil {
		return e
	}
	if e := limits.validate(); e != nil {
		return e
	}
	if r == nil || h == nil || visit == nil {
		return ErrConfig
	}
	var count, size uint64
	return r.ForEach([]byte("btc/evidence/v1/item/"), func(key, value []byte) error {
		count++
		size += uint64(len(value))
		if count > limits.MaxRecords || size > limits.MaxBytes {
			return ErrBudget
		}
		var rec record
		if e := decode(value, &rec); e != nil {
			return e
		}
		if rec.Format != 1 {
			return ErrState
		}
		c, e := verify(rec.Request, h, cfg, false)
		if e != nil {
			return e
		}
		if !bytes.Equal(key, candidateKey(c.Ref())) || c.Height() != rec.Height {
			return ErrState
		}
		return visit(c)
	})
}
