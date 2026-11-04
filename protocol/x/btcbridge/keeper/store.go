package keeper

import (
	"errors"

	storetypes "cosmossdk.io/store/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

// sdkStore is scoped to one serialized SDK call. It never retains a store or
// header cache across transactions, blocks, CheckTx or query contexts.
type sdkStore struct {
	ctx      sdk.Context
	key      storetypes.StoreKey
	readOnly bool
}

func newSDKStore(ctx sdk.Context, key storetypes.StoreKey, readOnly bool) *sdkStore {
	return &sdkStore{ctx: ctx, key: key, readOnly: readOnly}
}

type sdkReader struct{ store storetypes.KVStore }

func (r sdkReader) Get(key []byte) ([]byte, error) {
	return append([]byte(nil), r.store.Get(key)...), nil
}
func (r sdkReader) ForEach(prefix []byte, visit func([]byte, []byte) error) error {
	it := storetypes.KVStorePrefixIterator(r.store, prefix)
	defer it.Close()
	// The pinned SDK cache iterator reports "invalid cacheMergeIterator" from
	// Error after normal exhaustion. Follow its Valid/Next iteration contract;
	// storage panics propagate to the SDK rather than being converted to success.
	for ; it.Valid(); it.Next() {
		if e := it.Error(); e != nil {
			return e
		}
		if e := visit(append([]byte(nil), it.Key()...), append([]byte(nil), it.Value()...)); e != nil {
			return e
		}
	}
	return nil
}

type sdkWriter struct{ sdkReader }

func (w sdkWriter) Put(key, value []byte) error {
	if len(key) == 0 || len(value) == 0 {
		return errors.New("empty header storage key/value")
	}
	w.store.Set(key, value)
	return nil
}
func (w sdkWriter) Delete(key []byte) error {
	if len(key) == 0 {
		return errors.New("empty header storage key")
	}
	w.store.Delete(key)
	return nil
}
func (s *sdkStore) View(fn func(kv.Reader) error) error { return fn(sdkReader{s.ctx.KVStore(s.key)}) }
func (s *sdkStore) Update(fn func(kv.Writer) error) error {
	if s.readOnly {
		return errors.New("header query attempted storage mutation")
	}
	cache, write := s.ctx.CacheContext()
	if e := fn(sdkWriter{sdkReader{cache.KVStore(s.key)}}); e != nil {
		return e
	}
	write()
	return nil
}
