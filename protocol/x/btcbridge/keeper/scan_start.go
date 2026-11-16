package keeper

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
)

func (k Keeper) selectDepositScanStart(ctx sdk.Context, tip registry.Point) (registry.Point, error) {
	return registry.SelectScanStart(tip, func(p registry.Point) (registry.Point, error) {
		var hash chainhash.Hash
		copy(hash[:], p.Hash)
		info, err := k.Header(ctx, hash)
		if err != nil {
			return registry.Point{}, err
		}
		if !info.Canonical || uint32(info.Height) != p.Height {
			return registry.Point{}, registry.ErrNotReady
		}
		var header wire.BlockHeader
		if err = header.Deserialize(bytes.NewReader(info.Raw)); err != nil {
			return registry.Point{}, err
		}
		return registry.Point{Height: p.Height - 1, Hash: header.PrevBlock[:]}, nil
	})
}
