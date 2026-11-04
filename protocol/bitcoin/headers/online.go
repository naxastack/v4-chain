package headers

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var ErrContextBudget = errors.New("header ancestor read budget exceeded; retry a smaller batch")

type loadFailure struct{ err error }

func (c *Chain) catchLoad(err *error) {
	if r := recover(); r != nil {
		if failure, ok := r.(loadFailure); ok {
			*err = failure.err
			if !errors.Is(failure.err, ErrContextBudget) {
				c.storageFailure = failure.err
			}
			return
		}
		panic(r)
	}
}
func parentNode(n *node) *node {
	p := n.Parent()
	if p == nil {
		return nil
	}
	return p.(*node)
}
func canonicalKey(height int32) []byte {
	k := []byte("btc/headers/v2/canonical/0000")
	binary.BigEndian.PutUint32(k[len(k)-4:], uint32(height))
	return k
}

// OpenTrusted is exclusively for authenticated host state previously written by
// this module or fully validated Import. It does not validate arbitrary database
// contents. Never use it for an untrusted snapshot, RPC reply or external store.
// Each instance is call-local, with at most 4096 uncached node reads.
func OpenTrusted(cfg Config, store kv.Store, now time.Time) (*Chain, error) {
	if store == nil {
		return nil, errors.New("nil trusted header store")
	}
	c, e := New(cfg)
	if e != nil {
		return nil, e
	}
	var data []byte
	var m metadata
	e = store.View(func(r kv.Reader) error {
		var err error
		data, err = r.Get(metaKey)
		if err != nil {
			return err
		}
		if data == nil {
			return errors.New("missing trusted header state")
		}
		return strictJSON(data, &m)
	})
	if e != nil {
		return nil, e
	}
	if m.Format != 2 || m.Config != cfg || m.Count < 1 || m.Count > uint32(cfg.MaxRecords) || m.Tip.Height < 0 || uint64(m.Tip.Height)+1 > uint64(m.Count) || (m.Tip.Height > 0 && m.Tip.Revision == 0) || now.IsZero() || now.Unix() < m.Tip.LastProgress || m.Tip.LastProgress < 0 || len(m.RecoveryBatch) > cfg.MaxBatch {
		return nil, errors.New("invalid trusted header metadata")
	}
	e = store.View(func(r kv.Reader) error {
		b, err := r.Get(nodeKey(c.tip.header.BlockHash()))
		if err != nil {
			return err
		}
		g := record(c.tip)
		if len(b) != 116 || binary.BigEndian.Uint32(b[:4]) != 0 || !bytes.Equal(b[4:84], g.Header) || !bytes.Equal(b[84:], g.Work) {
			return errors.New("missing/corrupt trusted genesis")
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	c.store = store
	c.expectedMetadata = append([]byte(nil), data...)
	c.online = true
	c.nodeCount = m.Count
	c.status = m.Tip
	c.recoveryBatch = cloneBatch(m.RecoveryBatch)
	c.recoveryTime = m.RecoveryTime
	c.recovery = len(m.RecoveryBatch) > 0
	if !c.recovery && m.RecoveryTime != 0 {
		return nil, errors.New("recovery time without evidence")
	}
	if c.recovery && (m.RecoveryTime < m.Tip.LastProgress || m.RecoveryTime > now.Unix()) {
		return nil, errors.New("invalid trusted recovery time")
	}
	var err error
	func() {
		defer c.catchLoad(&err)
		c.tip = c.lookup(m.Tip.Hash)
		if c.tip == nil || c.tip.height != m.Tip.Height || c.canonicalHash(m.Tip.Height) != m.Tip.Hash {
			err = errors.New("invalid trusted header tip")
		}
	}()
	if err != nil {
		return nil, err
	}
	return c, nil
}
func (c *Chain) lookup(hash chainhash.Hash) *node {
	if n := c.nodes[hash]; n != nil {
		return n
	}
	if !c.online {
		return nil
	}
	c.reads++
	if c.reads > 4096 {
		panic(loadFailure{ErrContextBudget})
	}
	var value []byte
	e := c.store.View(func(r kv.Reader) error { var err error; value, err = r.Get(nodeKey(hash)); return err })
	if e != nil {
		panic(loadFailure{e})
	}
	if value == nil {
		return nil
	}
	if len(value) != 116 {
		panic(loadFailure{errors.New("corrupt trusted header record")})
	}
	var h wire.BlockHeader
	if e = h.Deserialize(bytes.NewReader(value[4:84])); e != nil {
		panic(loadFailure{e})
	}
	height := int32(binary.BigEndian.Uint32(value[:4]))
	work := new(big.Int).SetBytes(value[84:])
	if h.BlockHash() != hash || height < 0 || height >= 2147483647 || work.Sign() <= 0 {
		panic(loadFailure{errors.New("invalid trusted header fields")})
	}
	n := &node{height: height, header: h, work: work, lookup: c.lookup}
	c.nodes[hash] = n
	return n
}
func (c *Chain) canonicalHash(height int32) chainhash.Hash {
	if !c.online {
		return c.canonical[height]
	}
	var b []byte
	e := c.store.View(func(r kv.Reader) error { var err error; b, err = r.Get(canonicalKey(height)); return err })
	if e != nil {
		panic(loadFailure{e})
	}
	var hash chainhash.Hash
	if len(b) == 32 {
		copy(hash[:], b)
	} else if b != nil {
		panic(loadFailure{errors.New("invalid canonical index")})
	}
	return hash
}
func (c *Chain) enterRecovery(batch [][]byte, now time.Time) error {
	m := c.metadata()
	m.RecoveryBatch = cloneBatch(batch)
	m.RecoveryTime = now.Unix()
	if e := c.persist(m, nil, nil); e != nil {
		return e
	}
	c.recovery = true
	c.recoveryBatch = cloneBatch(batch)
	c.recoveryTime = now.Unix()
	return ErrRecoveryRequired
}

// HeaderInfo is an audit view. Canonical does not authorize issuance; hosts must
// also check readiness/confirmation and later observation/reserve safety gates.
type HeaderInfo struct {
	Hash      chainhash.Hash
	Height    int32
	Raw, Work []byte
	Canonical bool
}

func (c *Chain) Header(hash chainhash.Hash) (info HeaderInfo, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.catchLoad(&err)
	if c.storageFailure != nil {
		return info, c.storageFailure
	}
	n := c.lookup(hash)
	if n == nil {
		return info, ErrUnknownParent
	}
	r := record(n)
	return HeaderInfo{Hash: hash, Height: n.height, Raw: r.Header, Work: r.Work, Canonical: c.canonicalHash(n.height) == hash}, nil
}
