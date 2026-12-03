package keeper

import (
	"encoding/binary"
	"fmt"
	"sort"

	"cosmossdk.io/store/prefix"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

func typedSubaccountKey(owner string, accountType types.AccountType) []byte {
	key := make([]byte, 0, len(owner)+2)
	key = append(key, []byte(owner)...)
	key = append(key, 0)
	key = append(key, byte(accountType))
	return key
}

func nextBusinessSubaccountNumberKey(owner string) []byte {
	return []byte(owner)
}

// GetTypedSubaccount returns the business subaccount mapped to an owner and type.
func (k Keeper) GetTypedSubaccount(ctx sdk.Context, owner string, accountType types.AccountType) (types.SubaccountId, bool) {
	id, found, err := k.readTypedSubaccount(ctx, owner, accountType)
	if err != nil || !found {
		return types.SubaccountId{}, false
	}
	return id, true
}

// readTypedSubaccount reports a stored mapping without repairing it.
// Corrupt bytes are an error so callers can reject the operation instead of
// treating the mapping as absent and allocating over it.
func (k Keeper) readTypedSubaccount(
	ctx sdk.Context,
	owner string,
	accountType types.AccountType,
) (types.SubaccountId, bool, error) {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.TypedSubaccountKeyPrefix))
	value := store.Get(typedSubaccountKey(owner, accountType))
	if value == nil {
		return types.SubaccountId{}, false, nil
	}
	var id types.SubaccountId
	if err := k.cdc.Unmarshal(value, &id); err != nil {
		return types.SubaccountId{}, false, fmt.Errorf("invalid %s account mapping for %s", accountType, owner)
	}
	return id, true, nil
}

// SetTypedSubaccount stores the unique owner and business account type mapping.
func (k Keeper) SetTypedSubaccount(ctx sdk.Context, owner string, accountType types.AccountType, id types.SubaccountId) {
	k.SetTypedSubaccountBytes(ctx, owner, accountType, k.cdc.MustMarshal(&id))
}

// SetTypedSubaccountBytes stores mapping bytes without interpreting them.
func (k Keeper) SetTypedSubaccountBytes(
	ctx sdk.Context,
	owner string,
	accountType types.AccountType,
	raw []byte,
) {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.TypedSubaccountKeyPrefix))
	store.Set(typedSubaccountKey(owner, accountType), raw)
}

// GetTypedSubaccountBytes returns the stored mapping bytes, including unreadable ones.
func (k Keeper) GetTypedSubaccountBytes(
	ctx sdk.Context,
	owner string,
	accountType types.AccountType,
) []byte {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.TypedSubaccountKeyPrefix))
	return store.Get(typedSubaccountKey(owner, accountType))
}

// GetNextBusinessSubaccountNumber returns the next number to consider for an owner.
func (k Keeper) GetNextBusinessSubaccountNumber(ctx sdk.Context, owner string) uint32 {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.NextBusinessSubaccountNumberKeyPrefix))
	value := store.Get(nextBusinessSubaccountNumberKey(owner))
	if len(value) != 4 {
		return 1
	}
	return binary.BigEndian.Uint32(value)
}

// SetNextBusinessSubaccountNumber stores the next monotonic number for an owner.
func (k Keeper) SetNextBusinessSubaccountNumber(ctx sdk.Context, owner string, number uint32) {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.NextBusinessSubaccountNumberKeyPrefix))
	value := make([]byte, 4)
	binary.BigEndian.PutUint32(value, number)
	store.Set(nextBusinessSubaccountNumberKey(owner), value)
}

// AllocateBusinessSubaccount allocates and persists a unique business subaccount ID.
// The caller must commit the returned ID and mapping in the same cached context as
// its account creation state transition.
func (k Keeper) AllocateBusinessSubaccount(
	ctx sdk.Context,
	owner string,
	accountType types.AccountType,
) (types.SubaccountId, error) {
	if err := types.ValidateBusinessAccountType(accountType); err != nil {
		return types.SubaccountId{}, err
	}
	if _, exists, err := k.readTypedSubaccount(ctx, owner, accountType); err != nil {
		return types.SubaccountId{}, err
	} else if exists {
		return types.SubaccountId{}, types.ErrAccountTypeAlreadyExists
	}

	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.SubaccountKeyPrefix))
	number := k.GetNextBusinessSubaccountNumber(ctx, owner)
	if number == 0 {
		number = 1
	}
	for ; number <= types.MaxSubaccountIdNumber; number++ {
		id := types.SubaccountId{Owner: owner, Number: number}
		if store.Has(id.ToStateKey()) {
			continue
		}
		k.SetTypedSubaccount(ctx, owner, accountType, id)
		k.SetNextBusinessSubaccountNumber(ctx, owner, number+1)
		k.emitBusinessAccount(ctx, id, accountType)
		return id, nil
	}
	return types.SubaccountId{}, types.ErrSubaccountNumberExhausted
}

// GetAllTypedSubaccounts returns all persisted owner/type mappings in stable order.
// Unreadable mapping bytes are returned as an error and are not repaired or skipped.
func (k Keeper) GetAllTypedSubaccounts(ctx sdk.Context) ([]types.TypedSubaccount, error) {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.TypedSubaccountKeyPrefix))
	result := make([]types.TypedSubaccount, 0)
	iterator := store.Iterator(nil, nil)
	defer iterator.Close()
	for ; iterator.Valid(); iterator.Next() {
		key := iterator.Key()
		separator := -1
		for i, b := range key {
			if b == 0 {
				separator = i
				break
			}
		}
		if separator <= 0 || separator+1 >= len(key) {
			continue
		}
		owner := string(key[:separator])
		accountType := types.AccountType(key[separator+1])
		var id types.SubaccountId
		if err := k.cdc.Unmarshal(iterator.Value(), &id); err != nil {
			return nil, fmt.Errorf("invalid %s account mapping for %s", accountType, owner)
		}
		result = append(result, types.TypedSubaccount{
			Owner: owner, AccountType: accountType, SubaccountId: &id,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Owner != result[j].Owner {
			return result[i].Owner < result[j].Owner
		}
		return result[i].AccountType < result[j].AccountType
	})
	return result, nil
}

// GetAllNextBusinessSubaccountNumbers returns all persisted business cursors.
func (k Keeper) GetAllNextBusinessSubaccountNumbers(ctx sdk.Context) []types.BusinessSubaccountNumberCursor {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.NextBusinessSubaccountNumberKeyPrefix))
	result := make([]types.BusinessSubaccountNumberCursor, 0)
	iterator := store.Iterator(nil, nil)
	defer iterator.Close()
	for ; iterator.Valid(); iterator.Next() {
		result = append(result, types.BusinessSubaccountNumberCursor{
			Owner: string(iterator.Key()), NextNumber: binary.BigEndian.Uint32(iterator.Value()),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Owner < result[j].Owner })
	return result
}
func (k Keeper) EnsureSpotSubaccount(ctx sdk.Context, owner string) (types.SubaccountId, bool, error) {
	kind := types.AccountType_ACCOUNT_TYPE_SPOT
	id, exists, err := k.readTypedSubaccount(ctx, owner, kind)
	if err != nil {
		return types.SubaccountId{}, false, err
	}
	if exists {
		if id.Owner != owner || id.Number == 0 || id.Number > types.MaxSubaccountIdNumber ||
			!k.hasSubaccount(ctx, id) || k.GetSubaccount(ctx, id).AccountType != kind {
			return types.SubaccountId{}, false, fmt.Errorf("invalid SPOT account mapping for %s", owner)
		}
		return id, false, nil
	}
	id, err = k.AllocateBusinessSubaccount(ctx, owner, kind)
	if err != nil {
		return types.SubaccountId{}, false, err
	}
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: kind})
	return id, true, nil
}

func (k Keeper) EnsureDefaultPerpetualSubaccount(ctx sdk.Context, owner string) (types.SubaccountId, bool, error) {
	id := types.SubaccountId{Owner: owner, Number: 0}
	kind := types.AccountType_ACCOUNT_TYPE_PERPETUAL
	spot, spotExists, err := k.readTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	if err != nil {
		return types.SubaccountId{}, false, err
	}
	if spotExists && spot == id {
		return types.SubaccountId{}, false, fmt.Errorf("default PERPETUAL account conflicts with SPOT mapping for %s", owner)
	}
	if k.hasSubaccount(ctx, id) {
		account := k.GetSubaccount(ctx, id)
		switch account.AccountType {
		case kind:
			return id, false, nil
		case types.AccountType_ACCOUNT_TYPE_UNSPECIFIED:
			account.AccountType = kind
			k.SetSubaccount(ctx, account)
			return id, false, nil
		default:
			return types.SubaccountId{}, false, fmt.Errorf("default PERPETUAL account conflicts with %s for %s", account.AccountType, owner)
		}
	}
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: kind})
	ctx.EventManager().EmitEvent(sdk.NewEvent("default_perpetual_account_created",
		sdk.NewAttribute("owner", owner),
		sdk.NewAttribute("number", "0"),
		sdk.NewAttribute("account_type", kind.String()),
	))
	return id, true, nil
}
