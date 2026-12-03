// Package keeper hosts the Bitcoin core in SDK transaction-local stores.
// Public handlers and header/registry writes share SDK transaction caches.
package keeper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	storetypes "cosmossdk.io/store/types"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

var ErrUninitialized = errors.New("Bitcoin header module not initialized")
var paramsKey = []byte{0x01}

// Params and Genesis are internal host contracts, not public Proto messages.
// Only the approved isolated regtest scope is enabled by this implementation.
type Params struct {
	RuleVersion uint32
	Headers     headers.Config
}
type Genesis struct {
	Params   Params
	Snapshot []byte
}
type Status struct {
	Tip   headers.Tip
	Ready bool
}
type SubmitResult struct {
	Tip              headers.Tip
	Transition       headers.Transition
	RecoveryRequired bool
}
type BusinessSubaccounts interface {
	EnsureSpotSubaccount(sdk.Context, string) (satypes.SubaccountId, bool, error)
	EnsureDefaultPerpetualSubaccount(sdk.Context, string) (satypes.SubaccountId, bool, error)
}

func (k Keeper) WithBusinessSubaccounts(accounts BusinessSubaccounts) Keeper {
	k.businessSubaccounts = accounts
	return k
}

type Keeper struct {
	businessSubaccounts BusinessSubaccounts
	indexerEvents       BTCIndexerEvents
	redemptionBank      RedemptionBank
	tssTaskVerifier     func(string, types.TSSCeremony) error
	tssAuthority        string
	storeKey            storetypes.StoreKey
	assets              AssetReader
	bank                IssuerBank
}

func NewKeeper(key storetypes.StoreKey) Keeper {
	if key == nil {
		panic("nil Bitcoin header store key")
	}
	return Keeper{storeKey: key}
}

// WithIssuance installs only the private issuance capability, never a raw bank.
func (k Keeper) WithIssuance(assets AssetReader, bank IssuerBank) Keeper {
	k.assets, k.bank = assets, bank
	return k
}
func validateParams(p Params) error {
	if p.RuleVersion != 1 || p.Headers.Network != "regtest" {
		return errors.New("unsupported Bitcoin rule/network: isolated regtest only")
	}
	_, e := headers.New(p.Headers)
	return e
}
func (k Keeper) params(ctx sdk.Context) (Params, error) {
	b := ctx.KVStore(k.storeKey).Get(paramsKey)
	if b == nil {
		return Params{}, ErrUninitialized
	}
	var p Params
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&p); e != nil {
		return Params{}, e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return Params{}, errors.New("trailing Bitcoin params data")
	}
	if e := validateParams(p); e != nil {
		return Params{}, e
	}
	return p, nil
}

// InitGenesis is the only initialization entry. Existing state is never reset.
// Snapshot bytes must originate from the host's trusted genesis/export process.
func (k Keeper) InitGenesis(ctx sdk.Context, g Genesis) error {
	if e := validateParams(g.Params); e != nil {
		return e
	}
	cache, write := ctx.CacheContext()
	store := cache.KVStore(k.storeKey)
	it := store.Iterator(nil, nil)
	occupied := it.Valid()
	it.Close()
	if occupied {
		return errors.New("Bitcoin genesis namespace already populated")
	}
	s := newSDKStore(cache, k.storeKey, false)
	if len(g.Snapshot) > 0 {
		if _, e := headers.Import(g.Snapshot, s, ctx.BlockTime()); e != nil {
			return e
		}
		if _, e := headers.OpenExisting(g.Params.Headers, s, ctx.BlockTime()); e != nil {
			return fmt.Errorf("Bitcoin genesis params/snapshot mismatch: %w", e)
		}
	} else {
		if _, e := headers.Open(g.Params.Headers, s, ctx.BlockTime()); e != nil {
			return e
		}
	}
	b, e := json.Marshal(g.Params)
	if e != nil {
		return e
	}
	store.Set(paramsKey, b)
	write()
	return nil
}
func (k Keeper) chain(ctx sdk.Context, readOnly bool) (*headers.Chain, error) {
	p, e := k.params(ctx)
	if e != nil {
		return nil, e
	}
	return headers.OpenTrusted(p.Headers, newSDKStore(ctx, k.storeKey, readOnly), ctx.BlockTime())
}

// Status reports header state only, never issuance authorization or observer health.
func (k Keeper) Status(ctx sdk.Context) (Status, error) {
	c, e := k.chain(ctx, true)
	if e != nil {
		return Status{}, e
	}
	return Status{Tip: c.Tip(), Ready: c.Ready()}, nil
}
func (k Keeper) Confirmations(ctx sdk.Context, hash chainhash.Hash) (int32, error) {
	c, e := k.chain(ctx, true)
	if e != nil {
		return 0, e
	}
	return c.Confirmations(hash)
}
func (k Keeper) ExportGenesis(ctx sdk.Context) (Genesis, error) {
	p, e := k.params(ctx)
	if e != nil {
		return Genesis{}, e
	}
	c, e := k.chain(ctx, true)
	if e != nil {
		return Genesis{}, e
	}
	data, e := c.Export()
	if e != nil {
		return Genesis{}, e
	}
	return Genesis{Params: p, Snapshot: data}, nil
}

func (k Keeper) Header(ctx sdk.Context, hash chainhash.Hash) (headers.HeaderInfo, error) {
	c, e := k.chain(ctx, true)
	if e != nil {
		return headers.HeaderInfo{}, e
	}
	return c.Header(hash)
}

// SubmitHeaders writes only within the caller's SDK transaction. A newly verified
// recovery transition is a successful result: returning a handler error would
// otherwise roll the persistent safety latch back. Existing recovery rejects new
// requests. An outer transaction failure still rolls back all state and events.
func (k Keeper) SubmitHeaders(ctx sdk.Context, batch [][]byte) (SubmitResult, error) {
	if len(batch) < 1 || len(batch) > 128 {
		return SubmitResult{}, errors.New("header batch must contain 1..128 headers")
	}
	if e := k.checkOtherBTCPhase(ctx, lastEvidenceSubmissionHeight); e != nil {
		return SubmitResult{}, e
	}
	ctx.GasMeter().ConsumeGas(uint64(len(batch))*5000, "Bitcoin header validation budget")
	cache, write := ctx.CacheContext()
	changes, eventErr := k.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return SubmitResult{}, eventErr
	}
	c, e := k.chain(cache, false)
	if e != nil {
		return SubmitResult{}, e
	}
	if !c.Ready() {
		return SubmitResult{}, headers.ErrRecoveryRequired
	}
	transition, e := c.Submit(batch, ctx.BlockTime())
	recovery := errors.Is(e, headers.ErrRecoveryRequired)
	if e != nil && !recovery {
		return SubmitResult{}, e
	}
	result := SubmitResult{Tip: c.Tip(), Transition: transition, RecoveryRequired: recovery}
	if len(transition.Removed) > 0 {
		if e := k.displaceRemovedHeaders(cache, transition.Removed, changes); e != nil {
			return SubmitResult{}, e
		}
		if e := k.startSourceReconcile(cache); e != nil {
			return SubmitResult{}, e
		}
		if e := k.reconcileRegistry(cache, c); e != nil {
			return SubmitResult{}, e
		}
	}
	if recovery || len(transition.Added) > 0 {
		kind := "btc_headers_updated"
		if recovery {
			kind = "btc_headers_recovery_required"
		}
		cache.EventManager().EmitEvent(sdk.NewEvent(kind, sdk.NewAttribute("height", strconv.FormatInt(int64(result.Tip.Height), 10)), sdk.NewAttribute("hash", result.Tip.Hash.String()), sdk.NewAttribute("revision", strconv.FormatUint(result.Tip.Revision, 10))))
	}
	if e := k.markBTCPhase(cache, lastHeaderSubmissionHeight); e != nil {
		return SubmitResult{}, e
	}
	if eventErr = k.flushBTCEvents(cache, changes); eventErr != nil {
		return SubmitResult{}, eventErr
	}
	write()
	return result, nil
}
