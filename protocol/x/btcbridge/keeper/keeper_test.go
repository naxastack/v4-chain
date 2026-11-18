package keeper

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"cosmossdk.io/log"
	"cosmossdk.io/store"
	"cosmossdk.io/store/metrics"
	storetypes "cosmossdk.io/store/types"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var testBTCIndexerKey = storetypes.NewTransientStoreKey("btc_indexer_events")

func fixture(t *testing.T) (sdk.Context, Keeper) {
	t.Helper()
	db := dbm.NewMemDB()
	t.Cleanup(func() { _ = db.Close() })
	ms := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics.NewNoOpMetrics())
	key := storetypes.NewKVStoreKey("btcbridge")
	ms.MountStoreWithDB(key, storetypes.StoreTypeIAVL, db)
	ms.MountStoreWithDB(testBTCIndexerKey, storetypes.StoreTypeTransient, nil)
	if e := ms.LoadLatestVersion(); e != nil {
		t.Fatal(e)
	}
	ctx := sdk.NewContext(ms, tmproto.Header{Height: 1, Time: time.Unix(2000000000, 0)}, false, log.NewNopLogger())
	return ctx, NewKeeper(key)
}
func params() Params {
	return Params{RuleVersion: 1, Headers: headers.Config{Network: "regtest", MaxBatch: 128, MaxRecords: 100000, MaxRollback: 128}}
}
func mine(parent wire.BlockHeader, salt byte) wire.BlockHeader {
	h := wire.BlockHeader{Version: 4, PrevBlock: parent.BlockHash(), Timestamp: parent.Timestamp.Add(time.Minute), Bits: parent.Bits}
	h.MerkleRoot[0] = salt
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}
func raw(h wire.BlockHeader) []byte { var b bytes.Buffer; _ = h.Serialize(&b); return b.Bytes() }
func initChain(t *testing.T, ctx sdk.Context, k Keeper, p Params) {
	t.Helper()
	if e := k.InitGenesis(ctx, Genesis{Params: p}); e != nil {
		t.Fatal(e)
	}
}
func TestUninitializedAndMissingHeadersNeverAutoInitialize(t *testing.T) {
	ctx, k := fixture(t)
	if _, e := k.Status(ctx); !errors.Is(e, ErrUninitialized) {
		t.Fatal(e)
	}
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(a)}); !errors.Is(e, ErrUninitialized) {
		t.Fatal(e)
	}
	initChain(t, ctx, k, params())
	s := ctx.KVStore(k.storeKey)
	it := storetypes.KVStorePrefixIterator(s, []byte("btc/headers/"))
	var keys [][]byte
	for ; it.Valid(); it.Next() {
		keys = append(keys, append([]byte(nil), it.Key()...))
	}
	it.Close()
	for _, key := range keys {
		s.Delete(key)
	}
	if _, e := k.Status(ctx); e == nil {
		t.Fatal("missing header state silently initialized")
	}
}
func TestSDKOuterTransactionRollbackAndQueryPurity(t *testing.T) {
	ctx, k := fixture(t)
	initChain(t, ctx, k, params())
	before, e := k.ExportGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	tx, commit := ctx.CacheContext()
	if _, e = k.SubmitHeaders(tx, [][]byte{raw(a)}); e != nil {
		t.Fatal(e)
	}
	parent, _ := k.Status(ctx)
	child, _ := k.Status(tx)
	if parent.Tip.Height != 0 || child.Tip.Height != 1 {
		t.Fatal("escaped transaction cache")
	}
	if len(ctx.EventManager().Events()) != 0 || len(tx.EventManager().Events()) != 1 {
		t.Fatal("event escaped cache")
	}
	_, _ = k.Status(ctx)
	after, e := k.ExportGenesis(ctx)
	if e != nil || !bytes.Equal(before.Snapshot, after.Snapshot) {
		t.Fatal("query modified chain")
	}
	commit()
	actual, e := k.Status(ctx)
	if e != nil || actual.Tip.Height != 1 {
		t.Fatal("commit not visible")
	}
	failed, _ := ctx.CacheContext()
	if _, e = k.SubmitHeaders(failed, [][]byte{raw(mine(a, 2))}); e != nil {
		t.Fatal(e)
	}
	actual, _ = k.Status(ctx)
	if actual.Tip.Height != 1 {
		t.Fatal("discarded transaction leaked")
	}
}
func TestSDKRecoveryIsSuccessfulResultAndPersists(t *testing.T) {
	ctx, k := fixture(t)
	p := params()
	p.Headers.MaxRecords = 1
	initChain(t, ctx, k, p)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	tx, commit := ctx.CacheContext()
	result, e := k.SubmitHeaders(tx, [][]byte{raw(a)})
	if e != nil || !result.RecoveryRequired {
		t.Fatalf("recovery returned SDK rollback error: %v", e)
	}
	commit()
	fresh := NewKeeper(k.storeKey)
	state, e := fresh.Status(ctx)
	if e != nil || state.Ready || state.Tip.Height != 0 {
		t.Fatal("recovery state lost")
	}
	if _, e = fresh.Confirmations(ctx, a.PrevBlock); !errors.Is(e, headers.ErrRecoveryRequired) {
		t.Fatal(e)
	}
	if _, e = fresh.SubmitHeaders(ctx, [][]byte{raw(a)}); !errors.Is(e, headers.ErrRecoveryRequired) {
		t.Fatal("repeated submission changed recovery")
	}
	gen, e := fresh.ExportGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	other, copy := fixture(t)
	if e = copy.InitGenesis(other, gen); e != nil {
		t.Fatal(e)
	}
	state, e = copy.Status(other)
	if e != nil || state.Ready {
		t.Fatal("genesis lost recovery")
	}
}
func TestSDKInvalidBatchAndGenesisAreAtomic(t *testing.T) {
	ctx, k := fixture(t)
	bad := params()
	bad.RuleVersion = 2
	if e := k.InitGenesis(ctx, Genesis{Params: bad}); e == nil {
		t.Fatal("unknown rule accepted")
	}
	if _, e := k.Status(ctx); !errors.Is(e, ErrUninitialized) {
		t.Fatal("failed genesis partially wrote")
	}
	initChain(t, ctx, k, params())
	before, _ := k.ExportGenesis(ctx)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(a), {1}}); e == nil {
		t.Fatal("invalid batch accepted")
	}
	after, _ := k.ExportGenesis(ctx)
	if !bytes.Equal(before.Snapshot, after.Snapshot) || len(ctx.EventManager().Events()) != 0 {
		t.Fatal("invalid batch changed state/events")
	}
	if e := k.InitGenesis(ctx, Genesis{Params: params()}); e == nil {
		t.Fatal("reinitialization accepted")
	}
	other, k2 := fixture(t)
	mismatch := before
	mismatch.Params.Headers.MaxRecords--
	if e := k2.InitGenesis(other, mismatch); e == nil {
		t.Fatal("snapshot/config mismatch accepted")
	}
	if _, e := k2.Status(other); !errors.Is(e, ErrUninitialized) {
		t.Fatal("failed import wrote params")
	}
}
func TestSDKStoreReadYourWritesAndRollback(t *testing.T) {
	ctx, k := fixture(t)
	s := newSDKStore(ctx, k.storeKey, false)
	key := []byte("port/key")
	boom := errors.New("abort")
	if e := s.Update(func(w kv.Writer) error {
		if e := w.Put(key, []byte("value")); e != nil {
			return e
		}
		v, e := w.Get(key)
		if e != nil || string(v) != "value" {
			t.Fatal("no staged read")
		}
		return boom
	}); !errors.Is(e, boom) {
		t.Fatal(e)
	}
	if e := s.View(func(r kv.Reader) error {
		v, e := r.Get(key)
		if v != nil {
			t.Fatal("aborted write persisted")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e := newSDKStore(ctx, k.storeKey, true).Update(func(kv.Writer) error { t.Fatal("read-only callback entered"); return nil }); e == nil {
		t.Fatal("query allowed write")
	}
}

func TestSDKOutOfGasDoesNotChangeParent(t *testing.T) {
	ctx, k := fixture(t)
	initChain(t, ctx, k, params())
	before, e := k.ExportGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	tx, _ := ctx.CacheContext()
	tx = tx.WithGasMeter(storetypes.NewGasMeter(1))
	panicked := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(storetypes.ErrorOutOfGas); !ok {
					panic(r)
				}
				panicked = true
			}
		}()
		_, _ = k.SubmitHeaders(tx, [][]byte{raw(mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1))})
	}()
	if !panicked {
		t.Fatal("gas limit not enforced")
	}
	after, e := k.ExportGenesis(ctx)
	if e != nil || !bytes.Equal(before.Snapshot, after.Snapshot) || len(ctx.EventManager().Events()) != 0 {
		t.Fatal("out-of-gas modified parent")
	}
}
func TestSDKHostGasProbe(t *testing.T) {
	ctx, k := fixture(t)
	initChain(t, ctx, k, params())
	head := chaincfg.RegressionNetParams.GenesisBlock.Header
	for _, height := range []int{0, 128, 1024} {
		state, e := k.Status(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for int(state.Tip.Height) < height {
			batch := make([][]byte, 0, 128)
			for len(batch) < 128 && int(state.Tip.Height)+len(batch) < height {
				head = mine(head, byte(len(batch)+1))
				batch = append(batch, raw(head))
			}
			if _, e = k.SubmitHeaders(ctx, batch); e != nil {
				t.Fatal(e)
			}
			state, e = k.Status(ctx)
			if e != nil {
				t.Fatal(e)
			}
		}
		meter := storetypes.NewInfiniteGasMeter()
		queryCtx := ctx.WithGasMeter(meter)
		if _, e = k.Status(queryCtx); e != nil {
			t.Fatal(e)
		}
		t.Logf("stored_headers=%d status_gas=%d", height+1, meter.GasConsumed())
	}
}

func TestSDKOutOfGasDuringStagedWriteRollsBack(t *testing.T) {
	ctx, k := fixture(t)
	limited := ctx.WithGasMeter(storetypes.NewGasMeter(10000))
	s := newSDKStore(limited, k.storeKey, false)
	firstWritten := false
	panicked := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(storetypes.ErrorOutOfGas); !ok {
					panic(r)
				}
				panicked = true
			}
		}()
		_ = s.Update(func(w kv.Writer) error {
			if e := w.Put([]byte("a"), bytes.Repeat([]byte{1}, 100)); e != nil {
				return e
			}
			firstWritten = true
			return w.Put([]byte("b"), bytes.Repeat([]byte{2}, 100))
		})
	}()
	if !firstWritten || !panicked {
		t.Fatal("fault did not occur after first staged write")
	}
	if ctx.KVStore(k.storeKey).Get([]byte("a")) != nil || ctx.KVStore(k.storeKey).Get([]byte("b")) != nil {
		t.Fatal("mid-write gas panic leaked partial state")
	}
}
