package keeper

import (
	"bytes"
	"encoding/json"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"io"
)

type withdrawalImage struct {
	Version uint32
	Rows    []issuanceEntry
}

func (k Keeper) exportRedemption(ctx sdk.Context) ([]byte, error) {
	image := withdrawalImage{Version: 2}
	size := 0
	e := newSDKStore(ctx, k.storeKey, true).View(func(r kv.Reader) error {
		if e := redemption.ValidateState(r); e != nil {
			return e
		}
		return r.ForEach([]byte(redemption.Prefix), func(key, value []byte) error {
			size += len(key) + len(value)
			if size > 32<<20 || len(image.Rows) >= 1000000 {
				return redemption.ErrLimit
			}
			image.Rows = append(image.Rows, issuanceEntry{key, value})
			return nil
		})
	})
	if e != nil {
		return nil, e
	}
	if len(image.Rows) == 0 {
		return nil, nil
	}
	b, e := json.Marshal(image)
	if len(b) > 128<<20 {
		return nil, redemption.ErrLimit
	}
	return b, e
}
func (k Keeper) initRedemption(ctx sdk.Context, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if len(b) > 128<<20 {
		return redemption.ErrLimit
	}
	var image withdrawalImage
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&image) != nil || d.Decode(new(any)) != io.EOF || image.Version != 2 || len(image.Rows) > 1000000 {
		return redemption.ErrState
	}
	cache, write := ctx.CacheContext()
	s := cache.KVStore(k.storeKey)
	size := 0
	var last []byte
	for _, row := range image.Rows {
		size += len(row.Key) + len(row.Value)
		if !bytes.HasPrefix(row.Key, []byte(redemption.Prefix)) || len(row.Value) == 0 || len(row.Value) > 16384 || size > 32<<20 || (last != nil && bytes.Compare(last, row.Key) >= 0) || s.Has(row.Key) {
			return redemption.ErrState
		}
		s.Set(row.Key, row.Value)
		last = row.Key
	}
	if e := redemption.ValidateState(sdkReader{s}); e != nil {
		return e
	}
	if e := newSDKStore(cache, k.storeKey, true).View(func(r kv.Reader) error {
		return r.ForEach([]byte(redemption.Prefix+"request/"), func(key, value []byte) error {
			var req redemption.Request
			if json.Unmarshal(value, &req) != nil || req.ChainID != ctx.ChainID() {
				return redemption.ErrState
			}
			return nil
		})
	}); e != nil {
		return e
	}
	if e := k.checkEscrow(cache); e != nil {
		return e
	}
	write()
	return nil
}
