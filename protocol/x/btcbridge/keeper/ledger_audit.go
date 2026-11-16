package keeper

import (
	"context"
	"encoding/json"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// ExportLedgerAuditRows copies public committed module state without aggregating
// it. Private TSS shares and nonce stores live outside this SDK module.
func (k Keeper) ExportLedgerAuditRows(ctx sdk.Context, callCtx context.Context, emit func([]byte, json.RawMessage) error) error {
	it := ctx.KVStore(k.storeKey).Iterator(nil, nil)
	defer it.Close()
	for ; it.Valid(); it.Next() {
		if e := callCtx.Err(); e != nil {
			return e
		}
		if e := it.Error(); e != nil {
			return e
		}
		// Host parameter rows contain JSON too; all rows remain public bytes.
		if e := emit(append([]byte(nil), it.Key()...), append(json.RawMessage(nil), it.Value()...)); e != nil {
			return e
		}
	}
	return nil
}
