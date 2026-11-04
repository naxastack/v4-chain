// Package headers implements deterministic Bitcoin header selection without RPC,
// wall-clock access, Cosmos dependencies, transaction proofs, or asset issuance.
package headers

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sync"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var (
	ErrUnknownParent      = errors.New("unknown header parent")
	ErrNotCanonical       = errors.New("header is not canonical")
	ErrRecoveryRequired   = errors.New("header recovery required")
	ErrConflict           = errors.New("header state changed; reopen required")
	ErrStorageUnavailable = errors.New("header storage unavailable; reopen required")
)

// Config is immutable. Only genesis-based built-in networks are supported.
// These resource limits are test deployment limits, not production defaults.
type Config struct {
	Network                           string
	MaxBatch, MaxRecords, MaxRollback int
}
type Tip struct {
	Hash         chainhash.Hash
	Height       int32
	Revision     uint64
	LastProgress int64
}

// Removed is tip-first; Added is ancestor-first. Empty transitions are inert.
type Transition struct {
	CommonAncestor chainhash.Hash
	Removed, Added []chainhash.Hash
}
type node struct {
	height int32
	header wire.BlockHeader
	parent *node
	work   *big.Int
	lookup func(chainhash.Hash) *node
}

func (n *node) Height() int32    { return n.height }
func (n *node) Bits() uint32     { return n.header.Bits }
func (n *node) Timestamp() int64 { return n.header.Timestamp.Unix() }
func (n *node) Parent() blockchain.HeaderCtx {
	if n.height > 0 && n.parent == nil && n.lookup != nil {
		n.parent = n.lookup(n.header.PrevBlock)
		if n.parent == nil || n.parent.height != n.height-1 {
			panic(loadFailure{errors.New("missing/corrupt stored header ancestor")})
		}
	}
	if n.parent == nil {
		return nil
	}
	return n.parent
}
func (n *node) RelativeAncestorCtx(distance int32) blockchain.HeaderCtx {
	if distance < 0 {
		return nil
	}
	for distance > 0 && n != nil {
		p := n.Parent()
		if p == nil {
			n = nil
		} else {
			n = p.(*node)
		}
		distance--
	}
	if n == nil {
		return nil
	}
	return n
}

type context struct{ params *chaincfg.Params }

func (c context) ChainParams() *chaincfg.Params { return c.params }
func (c context) BlocksPerRetarget() int32 {
	return int32(c.params.TargetTimespan / c.params.TargetTimePerBlock)
}
func (c context) MinRetargetTimespan() int64 {
	return int64(c.params.TargetTimespan/time.Second) / c.params.RetargetAdjustmentFactor
}
func (c context) MaxRetargetTimespan() int64 {
	return int64(c.params.TargetTimespan/time.Second) * c.params.RetargetAdjustmentFactor
}
func (context) VerifyCheckpoint(int32, *chainhash.Hash) bool { return false }
func (context) FindPreviousCheckpoint() (blockchain.HeaderCtx, error) {
	return nil, errors.New("btcd checkpoints disabled: genesis ancestry required")
}

type consensusTime struct{ now time.Time }

func (s consensusTime) AdjustedTime() time.Time       { return s.now }
func (consensusTime) AddTimeSample(string, time.Time) {}
func (consensusTime) Offset() time.Duration           { return 0 }

// Chain selects headers independently of the SDK. New is memory-only; Open uses
// atomic storage. One live instance owns a store; stale writers fail closed.
type Chain struct {
	mu        sync.RWMutex
	config    Config
	params    *chaincfg.Params
	nodes     map[chainhash.Hash]*node
	canonical map[int32]chainhash.Hash
	tip       *node
	status    Tip
	recovery  bool
	// Retain the validated candidate identity for recovery, never its caller's garbage.
	recoveryCandidate chainhash.Hash
	recoveryBatch     [][]byte
	recoveryTime      int64
	store             kv.Store
	expectedMetadata  []byte
	storageFailure    error
	nodeCount         uint32
	online            bool
	reads             int
}

func New(cfg Config) (*Chain, error) {
	if cfg.MaxBatch < 1 || cfg.MaxBatch > 128 || cfg.MaxRecords < 1 || cfg.MaxRecords > 100000 || cfg.MaxRollback < 1 || cfg.MaxRollback > 128 {
		return nil, errors.New("invalid resource limits")
	}
	var p *chaincfg.Params
	switch cfg.Network {
	case "regtest":
		p = &chaincfg.RegressionNetParams
	case "mainnet":
		p = &chaincfg.MainNetParams
	case "testnet3":
		p = &chaincfg.TestNet3Params
	default:
		return nil, errors.New("unsupported Bitcoin network")
	}
	g := p.GenesisBlock.Header
	hash := g.BlockHash()
	n := &node{header: g, work: blockchain.CalcWork(g.Bits)}
	return &Chain{config: cfg, params: p, nodes: map[chainhash.Hash]*node{hash: n}, canonical: map[int32]chainhash.Hash{0: hash}, tip: n, status: Tip{Hash: hash}, nodeCount: 1}, nil
}
func (c *Chain) Tip() Tip { c.mu.RLock(); defer c.mu.RUnlock(); return c.status }
func (c *Chain) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return !c.recovery && c.storageFailure == nil
}
func (c *Chain) Confirmations(hash chainhash.Hash) (count int32, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.catchLoad(&err)
	if c.storageFailure != nil {
		return 0, c.storageFailure
	}
	if c.recovery {
		return 0, ErrRecoveryRequired
	}
	n := c.lookup(hash)
	if n == nil || c.canonicalHash(n.height) != hash {
		return 0, ErrNotCanonical
	}
	return c.tip.height - n.height + 1, nil
}

// Submit validates the whole ordered batch before changing state. Callers must
// pass the SDK consensus block time, never local time or a Bitcoin RPC clock.
// Non-winning branches are not stored; resubmit their complete ancestry later.
func (c *Chain) Submit(batch [][]byte, now time.Time) (result Transition, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.catchLoad(&err)
	empty := Transition{}
	if c.storageFailure != nil {
		return empty, c.storageFailure
	}
	if c.recovery {
		return empty, ErrRecoveryRequired
	}
	if len(batch) == 0 || len(batch) > c.config.MaxBatch {
		return empty, errors.New("invalid header batch length")
	}
	if now.IsZero() || now.Unix() < 0 || now.Unix() < c.status.LastProgress {
		return empty, errors.New("invalid consensus time")
	}
	pending := make(map[chainhash.Hash]*node, len(batch))
	best := c.tip
	for i, data := range batch {
		if len(data) != 80 {
			return empty, fmt.Errorf("header %d: expected 80 bytes", i)
		}
		var h wire.BlockHeader
		if err := h.Deserialize(bytes.NewReader(data)); err != nil {
			return empty, err
		}
		hash := h.BlockHash()
		if c.lookup(hash) != nil {
			continue
		}
		if _, ok := pending[hash]; ok {
			continue
		}
		parent := pending[h.PrevBlock]
		if parent == nil {
			parent = c.lookup(h.PrevBlock)
		}
		if parent == nil {
			return empty, fmt.Errorf("header %d: %w", i, ErrUnknownParent)
		}
		if parent.height >= math.MaxInt32-1 {
			return empty, errors.New("header height limit")
		}
		if err := blockchain.CheckBlockHeaderSanity(&h, c.params.PowLimit, consensusTime{now}, blockchain.BFNone); err != nil {
			return empty, fmt.Errorf("header %d: %w", i, err)
		}
		// Skip only btcd's hard-coded checkpoints; never skip difficulty or MTP.
		if err := blockchain.CheckBlockHeaderContext(&h, parent, blockchain.BFNone, context{c.params}, true); err != nil {
			return empty, fmt.Errorf("header %d: %w", i, err)
		}
		work := new(big.Int).Add(parent.work, blockchain.CalcWork(h.Bits))
		if work.BitLen() > 256 {
			return empty, errors.New("cumulative work overflow")
		}
		n := &node{height: parent.height + 1, header: h, parent: parent, work: work}
		pending[hash] = n
		if n.work.Cmp(best.work) > 0 {
			best = n
		}
	}
	if best == c.tip {
		return empty, nil
	}
	left, right := c.tip, best
	r := Transition{}
	for left != right {
		if len(r.Removed) > c.config.MaxRollback || len(r.Removed)+len(r.Added) >= c.config.MaxRollback+c.config.MaxBatch {
			return empty, c.enterRecovery(batch, now)
		}
		if left.height >= right.height {
			r.Removed = append(r.Removed, left.header.BlockHash())
			left = parentNode(left)
		} else {
			r.Added = append(r.Added, right.header.BlockHash())
			right = parentNode(right)
		}
	}
	r.CommonAncestor = left.header.BlockHash()
	for i, j := 0, len(r.Added)-1; i < j; i, j = i+1, j-1 {
		r.Added[i], r.Added[j] = r.Added[j], r.Added[i]
	}
	// Count only winning ancestry. Unselected batch branches cannot consume storage.
	newNodes := make(map[chainhash.Hash]*node)
	for n := best; n != nil; n = parentNode(n) {
		h := n.header.BlockHash()
		if _, ok := c.nodes[h]; ok {
			break
		}
		newNodes[h] = n
	}
	if len(r.Removed) > c.config.MaxRollback || int(c.nodeCount)+len(newNodes) > c.config.MaxRecords {
		return empty, c.enterRecovery(batch, now)
	}
	if c.status.Revision == math.MaxUint64 {
		return empty, errors.New("revision overflow")
	}
	m := c.metadata()
	m.Count = c.nodeCount + uint32(len(newNodes))
	m.Tip = Tip{Hash: best.header.BlockHash(), Height: best.height, Revision: c.status.Revision + 1, LastProgress: now.Unix()}
	if err := c.persist(m, newNodes, &r); err != nil {
		return empty, err
	}
	for h, n := range newNodes {
		c.nodes[h] = n
	}
	for _, hash := range r.Removed {
		delete(c.canonical, c.nodes[hash].height)
	}
	for _, hash := range r.Added {
		c.canonical[c.nodes[hash].height] = hash
	}
	c.tip = best
	c.nodeCount = m.Count
	c.status = Tip{Hash: best.header.BlockHash(), Height: best.height, Revision: c.status.Revision + 1, LastProgress: now.Unix()}
	return r, nil
}
