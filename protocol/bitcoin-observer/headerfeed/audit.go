package headerfeed

import (
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// Audit checks durable publication references without querying or advancing.
func Audit(ctx context.Context, db *store.Store, account string) error {
	return db.View(func(v store.View) error {
		p, e := load(v, account)
		if e != nil {
			return e
		}
		var previous chainhash.Hash
		for height, hash := range p.Hashes {
			if e = ctx.Err(); e != nil {
				return e
			}
			raw, e := history.ReadBlockFrom(v, hash)
			if e != nil {
				return errors.Join(ErrState, e)
			}
			prior, e := parent(raw)
			if e != nil || prior != previous {
				return ErrState
			}
			item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, int64(height), hash, raw[:80])
			if e != nil {
				return e
			}
			if _, e = outbox.CheckWorkFrom(v, account, item); e != nil {
				return e
			}
			previous = hash
		}
		return nil
	})
}
