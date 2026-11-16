package noderuntime

import (
	"context"
	"errors"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/headerfeed"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/reorg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// driver is owned by one runtime worker. It neither starts goroutines nor signs
// messages. Each tick is bounded; only one queue consumer may own this account.
type driver struct {
	v2             *registry.RegistryDB
	v2Source       registry.SourceV2
	v2Cache        *registry.CachedReader
	v2CacheID      string
	db             *store.Store
	source         history.Source
	history        *history.History
	queue          *outbox.Queue
	chain, account string
}
type tickResult struct {
	IndexedHash                     string
	Next                            uint32
	Covered, Assembled              bool
	Phase                           string
	HeartbeatReady, HeartbeatQueued bool
	HeaderPublicationNext           uint32
}

func newDriver(db *store.Store, source history.Source, chain, account string) (*driver, error) {
	if db == nil || source == nil || chain == "" || account == "" || len(account) > 128 {
		return nil, store.ErrConfig
	}
	if e := statemigration.EnsureOperational(db, nil); e != nil {
		return nil, e
	}
	h, e := history.New(db)
	if e != nil {
		return nil, e
	}
	q, e := outbox.New(db, account)
	if e != nil {
		return nil, e
	}
	var revision uint64
	if e = db.View(func(v store.View) error { revision = v.Revision; return nil }); e != nil {
		return nil, e
	}
	if _, e = db.Update(revision, func(tx *store.Tx) error { return outbox.ArchiveLegacy(tx, account) }); e != nil {
		return nil, e
	}
	return &driver{db: db, source: source, history: h, queue: q, chain: chain, account: account}, nil
}

func (d *driver) step(ctx context.Context, index *registry.Index, tip registry.Point) (tickResult, error) {
	result := tickResult{Phase: "waiting_history"}
	if e := ctx.Err(); e != nil {
		return result, e
	}
	page, e := index.SnapshotPage()
	if e != nil {
		return result, e
	}
	var revision uint64
	if e = d.db.View(func(v store.View) error { revision = v.Revision; return safety.Check(v) }); e != nil {
		return result, e
	}
	if _, e = registry.InstallSnapshot(d.db, revision, d.chain, page); e != nil {
		return result, e
	}
	recovery := reorg.Coordinator{DB: d.db, Source: d.source, Chain: d.chain, Account: d.account, MaxDepth: history.MaxBlocks}
	if _, e = recovery.Recover(ctx, tip); e != nil {
		if errors.Is(e, reorg.ErrNotAligned) {
			feed := headerfeed.Worker{DB: d.db, Source: d.source, Account: d.account}
			publication, err := feed.Step(ctx, tip)
			if err != nil {
				return result, err
			}
			result.HeaderPublicationNext = publication.Next
			result.Next, err = d.history.Next()
			if err != nil {
				return result, err
			}
			if result.Next > 0 {
				hash, err := d.history.Hash(ctx, int64(result.Next-1))
				if err != nil {
					return result, err
				}
				result.IndexedHash = hash.String()
			}
			result.Phase = "waiting_accepted_fork"
			return result, nil
		}
		return result, e
	}
	next, e := d.history.Next()
	if e != nil {
		return result, e
	}
	if next <= tip.Height {
		_, e = d.history.ExtendStaged(ctx, d.source, func(tx *store.Tx, height uint32, hash chainhash.Hash, header []byte) error {
			item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, int64(height), hash, header)
			if e != nil {
				return e
			}
			_, e = outbox.Stage(tx, d.account, []outbox.Item{item})
			return e
		})
		if e != nil {
			return result, e
		}
		next++
	}
	result.Next = next
	if next > 0 {
		indexed, e := d.history.Hash(ctx, int64(next-1))
		if e != nil {
			return result, e
		}
		result.IndexedHash = indexed.String()
	}
	// Local source work never outruns either the complete durable prefix or the
	// accepted fixed-S tip. Forward headers above it remain queued independently.
	if next <= page.Tip.Height {
		return result, nil
	}
	worker := backfill.Worker{DB: d.db, History: d.history, Chain: d.chain}
	progress, e := worker.Step(ctx)
	if e != nil {
		return result, e
	}
	result.Covered = progress.Done
	result.Phase = "backfilling"
	if !progress.Done {
		return result, nil
	}
	// A version-zero registry has no canonical address scope yet, but headers
	// must still move. Never fabricate registry version one to assemble a vote.
	if page.Snapshot.Version == 0 {
		result.Phase = "waiting_registrations"
		return result, nil
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	assembly := certification.Worker{EvidenceOnly: true, DB: d.db, History: d.history, Chain: d.chain, Account: d.account, Observer: d.account, HeaderBase: registry.Point{Hash: g[:]}, RuleVersion: 1, Epoch: page.Snapshot.Height / 100}
	assembled, e := assembly.Step(ctx)
	if e != nil {
		return result, e
	}
	result.Assembled = assembled.Done
	result.Phase = "assembling"
	if assembled.Done {
		result.Phase = "waiting_transport"
	}
	// D13 has not supplied signing/currentness/receipt adapters. Pending is the
	// only honest outcome; no mock transport may be installed by node defaults.
	return result, nil
}
