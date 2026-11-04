package headers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var metaKey = []byte("btc/headers/v1/meta")
var nodePrefix = []byte("btc/headers/v1/node/")

const maxSnapshotBytes = 64 << 20

type metadata struct {
	Format        uint32
	Config        Config
	Tip           Tip
	RecoveryBatch [][]byte
	RecoveryTime  int64
	Count         uint32 `json:",omitempty"`
}
type headerRecord struct {
	Height int32
	Header []byte
	Work   []byte `json:",omitempty"`
}
type snapshot struct {
	Metadata metadata
	Headers  []headerRecord
}

func (c *Chain) metadata() metadata {
	return metadata{Format: 2, Config: c.config, Tip: c.status, RecoveryBatch: cloneBatch(c.recoveryBatch), RecoveryTime: c.recoveryTime, Count: c.nodeCount}
}
func cloneBatch(batch [][]byte) [][]byte {
	if len(batch) == 0 {
		return nil
	}
	out := make([][]byte, len(batch))
	for i, b := range batch {
		out[i] = append([]byte(nil), b...)
	}
	return out
}
func strictJSON(data []byte, out any) error {
	if len(data) > maxSnapshotBytes {
		return errors.New("header snapshot too large")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return errors.New("trailing header snapshot data")
	}
	return nil
}
func record(n *node) headerRecord {
	var b bytes.Buffer
	_ = n.header.Serialize(&b)
	return headerRecord{Height: n.height, Header: b.Bytes(), Work: n.work.FillBytes(make([]byte, 32))}
}
func sortRecords(rs []headerRecord) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].Height != rs[j].Height {
			return rs[i].Height < rs[j].Height
		}
		return bytes.Compare(rs[i].Header, rs[j].Header) < 0
	})
}
func (c *Chain) snapshot() snapshot {
	s := snapshot{Metadata: c.metadata(), Headers: make([]headerRecord, 0, len(c.nodes))}
	for _, n := range c.nodes {
		s.Headers = append(s.Headers, record(n))
	}
	sortRecords(s.Headers)
	return s
}

// Export includes historical selected orphan headers and the recovery evidence.
// It is deterministic for identical state. It is not an authenticity signature.
func (c *Chain) Export() ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.storageFailure != nil {
		return nil, c.storageFailure
	}
	if c.online {
		full, e := OpenExisting(c.config, c.store, time.Unix(max(c.status.LastProgress, c.recoveryTime), 0))
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(full.expectedMetadata, c.expectedMetadata) {
			return nil, ErrConflict
		}
		return json.Marshal(full.snapshot())
	}
	return json.Marshal(c.snapshot())
}

// Open initializes an empty namespace or verifies existing records. now must be
// supplied by the host's trusted consensus context. It never repairs/reinitializes
// a partially present namespace. Config changes require a separate protocol.
func Open(cfg Config, store kv.Store, now time.Time) (*Chain, error) {
	return open(cfg, store, now, true)
}

// OpenExisting never initializes missing state. SDK handlers and queries must
// use this entry; only an explicit genesis operation may call Open or Import.
func OpenExisting(cfg Config, store kv.Store, now time.Time) (*Chain, error) {
	return open(cfg, store, now, false)
}

func open(cfg Config, store kv.Store, now time.Time, initialize bool) (*Chain, error) {
	if store == nil {
		return nil, errors.New("nil header store")
	}
	base, e := New(cfg)
	if e != nil {
		return nil, e
	}
	if now.IsZero() || now.Unix() < 0 {
		return nil, errors.New("invalid initialization time")
	}
	var m []byte
	s := snapshot{}
	e = store.View(func(r kv.Reader) error {
		var err error
		m, err = r.Get(metaKey)
		if err != nil {
			return err
		}
		if m != nil {
			if err = strictJSON(m, &s.Metadata); err != nil {
				return err
			}
			if s.Metadata.Format != 2 {
				return errors.New("legacy header database: export with its original version and Import into an empty v2 namespace")
			}
		}
		return r.ForEach(nodePrefix, func(key, value []byte) error {
			if len(s.Headers) >= cfg.MaxRecords {
				return errors.New("stored header limit exceeded")
			}
			if len(key) != len(nodePrefix)+32 || len(value) != 116 {
				return errors.New("invalid stored header record")
			}
			var h wire.BlockHeader
			if err := h.Deserialize(bytes.NewReader(value[4:84])); err != nil {
				return err
			}
			hash := h.BlockHash()
			if !bytes.Equal(key[len(nodePrefix):], hash[:]) {
				return errors.New("stored header hash mismatch")
			}
			s.Headers = append(s.Headers, headerRecord{Height: int32(binary.BigEndian.Uint32(value[:4])), Header: append([]byte(nil), value[4:84]...), Work: append([]byte(nil), value[84:]...)})
			return nil
		})
	})
	if e != nil {
		return nil, e
	}
	if m == nil {
		if !initialize {
			return nil, errors.New("missing Bitcoin header state")
		}
		if len(s.Headers) != 0 {
			return nil, errors.New("headers without metadata")
		}
		base.status.LastProgress = now.Unix()
		base.store = store
		if e = base.persist(base.metadata(), base.nodes, nil); e != nil {
			return nil, e
		}
		return base, nil
	}
	if s.Metadata.Config != cfg {
		return nil, errors.New("persisted header configuration mismatch")
	}
	c, e := validateSnapshot(s, now)
	if e != nil {
		return nil, e
	}
	c.store = store
	c.expectedMetadata = append([]byte(nil), m...)
	e = store.View(func(r kv.Reader) error {
		for height, hash := range c.canonical {
			b, err := r.Get(canonicalKey(height))
			if err != nil {
				return err
			}
			if !bytes.Equal(b, hash[:]) {
				return errors.New("corrupt canonical header index")
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return c, nil
}

// Import verifies all state before atomically writing an empty namespace. It
// never overwrites an existing chain or clears a stored recovery latch.
func Import(data []byte, store kv.Store, now time.Time) (*Chain, error) {
	if store == nil {
		return nil, errors.New("nil header store")
	}
	var s snapshot
	if e := strictJSON(data, &s); e != nil {
		return nil, e
	}
	c, e := validateSnapshot(s, now)
	if e != nil {
		return nil, e
	}
	e = store.View(func(r kv.Reader) error {
		var occupied bool
		if e := r.ForEach(nodePrefix, func([]byte, []byte) error { occupied = true; return nil }); e != nil {
			return e
		}
		if occupied {
			return errors.New("occupied header namespace")
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	c.store = store
	if e = c.persist(c.metadata(), c.nodes, nil); e != nil {
		return nil, e
	}
	return c, nil
}

func validateSnapshot(s snapshot, now time.Time) (*Chain, error) {
	m := s.Metadata
	if m.Format != 1 && m.Format != 2 {
		return nil, errors.New("unsupported header format")
	}
	c, e := New(m.Config)
	if e != nil {
		return nil, e
	}
	if now.IsZero() || now.Unix() < m.Tip.LastProgress || m.Tip.LastProgress < 0 {
		return nil, errors.New("invalid snapshot consensus time")
	}
	if len(s.Headers) < 1 || len(s.Headers) > m.Config.MaxRecords {
		return nil, errors.New("invalid snapshot record count")
	}
	if m.Format == 2 && m.Count != uint32(len(s.Headers)) {
		return nil, errors.New("snapshot record count mismatch")
	}
	sortRecords(s.Headers)
	seen := make(map[chainhash.Hash]bool, len(s.Headers))
	genesis := c.tip.header.BlockHash()
	for _, r := range s.Headers {
		if len(r.Header) != 80 {
			return nil, errors.New("invalid snapshot header length")
		}
		var h wire.BlockHeader
		if e = h.Deserialize(bytes.NewReader(r.Header)); e != nil {
			return nil, e
		}
		hash := h.BlockHash()
		if seen[hash] {
			return nil, errors.New("duplicate snapshot header")
		}
		seen[hash] = true
		if hash == genesis {
			if r.Height != 0 {
				return nil, errors.New("genesis height mismatch")
			}
			if len(r.Work) > 0 && !bytes.Equal(r.Work, c.tip.work.FillBytes(make([]byte, 32))) {
				return nil, errors.New("genesis work mismatch")
			}
			continue
		}
		parent := c.nodes[h.PrevBlock]
		if parent == nil || r.Height <= 0 || parent.height != r.Height-1 || r.Height >= 2147483647 {
			return nil, ErrUnknownParent
		}
		if e = blockchain.CheckBlockHeaderSanity(&h, c.params.PowLimit, consensusTime{now}, blockchain.BFNone); e != nil {
			return nil, e
		}
		if e = blockchain.CheckBlockHeaderContext(&h, parent, blockchain.BFNone, context{c.params}, true); e != nil {
			return nil, e
		}
		n := &node{height: r.Height, header: h, parent: parent, work: blockchain.CalcWork(h.Bits)}
		n.work.Add(n.work, parent.work)
		if n.work.BitLen() > 256 {
			return nil, errors.New("snapshot work overflow")
		}
		if len(r.Work) > 0 && !bytes.Equal(r.Work, n.work.FillBytes(make([]byte, 32))) {
			return nil, errors.New("stored work mismatch")
		}
		c.nodes[hash] = n
	}
	if !seen[genesis] {
		return nil, errors.New("missing snapshot genesis")
	}
	tip := c.nodes[m.Tip.Hash]
	if tip == nil || tip.height != m.Tip.Height {
		return nil, errors.New("snapshot tip mismatch")
	}
	if (tip.height > 0 && m.Tip.Revision == 0) || (m.Tip.Revision == 0 && len(c.nodes) != 1) {
		return nil, errors.New("invalid snapshot revision")
	}
	for _, n := range c.nodes {
		if n.work.Cmp(tip.work) > 0 {
			return nil, errors.New("snapshot selected lower-work tip")
		}
	}
	c.tip = tip
	c.status = m.Tip
	c.nodeCount = uint32(len(c.nodes))
	c.canonical = make(map[int32]chainhash.Hash)
	for n := tip; n != nil; n = n.parent {
		c.canonical[n.height] = n.header.BlockHash()
	}
	if len(m.RecoveryBatch) > 0 {
		if m.RecoveryTime < m.Tip.LastProgress || m.RecoveryTime > now.Unix() {
			return nil, errors.New("invalid recovery time")
		}
		if _, e = c.Submit(m.RecoveryBatch, time.Unix(m.RecoveryTime, 0)); !errors.Is(e, ErrRecoveryRequired) {
			return nil, fmt.Errorf("invalid recovery evidence: %v", e)
		}
	} else if m.RecoveryTime != 0 {
		return nil, errors.New("recovery time without evidence")
	}
	return c, nil
}

func nodeKey(hash chainhash.Hash) []byte {
	return append(append([]byte(nil), nodePrefix...), hash[:]...)
}
func (c *Chain) persist(m metadata, newNodes map[chainhash.Hash]*node, transition *Transition) error {
	if c.store == nil {
		return nil
	}
	encoded, e := json.Marshal(m)
	if e != nil {
		return e
	}
	keys := make([]chainhash.Hash, 0, len(newNodes))
	for hash := range newNodes {
		keys = append(keys, hash)
	}
	sort.Slice(keys, func(i, j int) bool { return bytes.Compare(keys[i][:], keys[j][:]) < 0 })
	e = c.store.Update(func(w kv.Writer) error {
		current, err := w.Get(metaKey)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, c.expectedMetadata) {
			return ErrConflict
		}
		for _, hash := range keys {
			r := record(newNodes[hash])
			value := make([]byte, 4, 116)
			binary.BigEndian.PutUint32(value, uint32(r.Height))
			value = append(value, r.Header...)
			value = append(value, r.Work...)
			if err = w.Put(nodeKey(hash), value); err != nil {
				return err
			}
		}
		if c.expectedMetadata == nil {
			heights := make([]int, 0, len(c.canonical))
			for h := range c.canonical {
				heights = append(heights, int(h))
			}
			sort.Ints(heights)
			for _, h := range heights {
				hash := c.canonical[int32(h)]
				if err = w.Put(canonicalKey(int32(h)), hash[:]); err != nil {
					return err
				}
			}
		}
		if transition != nil {
			for _, hash := range transition.Removed {
				if err = w.Delete(canonicalKey(c.nodes[hash].height)); err != nil {
					return err
				}
			}
			for _, hash := range transition.Added {
				n := newNodes[hash]
				if n == nil {
					n = c.nodes[hash]
				}
				if n == nil {
					return errors.New("missing transition node")
				}
				if err = w.Put(canonicalKey(n.height), hash[:]); err != nil {
					return err
				}
			}
		}
		return w.Put(metaKey, encoded)
	})
	if e != nil {
		if errors.Is(e, ErrConflict) {
			c.storageFailure = ErrConflict
		} else {
			c.storageFailure = fmt.Errorf("%w: %v", ErrStorageUnavailable, e)
		}
		return c.storageFailure
	}
	c.expectedMetadata = encoded
	return nil
}
