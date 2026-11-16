// Package scan discovers facts only. It performs no mint, coverage vote, durable
// checkpoint update, Bitcoin signature validation or naxa consensus operation.
package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
)

type Located struct {
	BlockHash chainhash.Hash
	Height    int64
}
type Source interface {
	Hash(context.Context, int64) (chainhash.Hash, error)
	Block(context.Context, chainhash.Hash) ([]byte, error)
	Locate(context.Context, chainhash.Hash) (Located, error)
}

// ContextSource must resolve against the spending position, or fail closed.
// Existing RPC sources retain their legacy adapter; P2P sources need this port.
type ContextSource interface {
	LocateBefore(context.Context, chainhash.Hash, int64, uint32) (Located, error)
}

// InspectBlock reuses the complete decoder for bounded historical indexing.
// It is not full Bitcoin script/UTXO validation or proof of current acceptance.
func InspectBlock(raw []byte, hash chainhash.Hash) (chainhash.Hash, []chainhash.Hash, error) {
	d, err := decode(raw, hash, DefaultConfig())
	if err != nil {
		return chainhash.Hash{}, nil, err
	}
	ids := make([]chainhash.Hash, len(d.block.Transactions))
	for n, tx := range d.block.Transactions {
		ids[n] = tx.TxHash()
	}
	return d.block.Header.PrevBlock, ids, nil
}

// CheckEvidenceBlock binds every supplied position to the actual transaction
// in a complete decoded block. It reuses the same evidence constructor as Read;
// a matching Merkle branch alone is not treated as unique position authority.
func CheckEvidenceBlock(raw []byte, hash chainhash.Hash, height int64, proofs []Evidence) error {
	d, e := decode(raw, hash, DefaultConfig())
	if e != nil {
		return e
	}
	for _, p := range proofs {
		if height < 0 || p.Height != height || p.BlockHash != hash || uint64(p.TxIndex) >= uint64(len(d.block.Transactions)) {
			return errors.New("evidence position mismatch")
		}
		want := d.evidence(hash, height, int(p.TxIndex))
		if p.TxID != want.TxID || !bytes.Equal(p.Header, want.Header) || !bytes.Equal(p.RawTx, want.RawTx) || len(p.Siblings) != len(want.Siblings) {
			return errors.New("evidence differs from complete block")
		}
		for n := range p.Siblings {
			if p.Siblings[n] != want.Siblings[n] {
				return errors.New("evidence branch differs from complete block")
			}
		}
	}
	return nil
}

type Config struct{ MaxBlockBytes, MaxTxBytes, MaxEvents, MaxEvidenceBytes, MaxPrevBlocks int }

func DefaultConfig() Config { return Config{4 << 20, 100 << 10, 4096, 1 << 20, 128} }

type Evidence struct {
	Header          []byte
	TxID, BlockHash chainhash.Hash
	Height          int64
	TxIndex         uint32
	RawTx           []byte
	Siblings        []chainhash.Hash
}
type Kind uint8

const (
	Input Kind = iota
	Output
)

type Event struct {
	Phase            string
	Kind             Kind
	TxID             chainhash.Hash
	TxIndex, IOIndex uint32
	Previous         *wire.OutPoint
	Script           []byte
	AmountSat        int64
	RegistrationID   uint64
	Recipient        string
}
type Result struct {
	Height                    int64
	Hash, Parent, GenesisHash chainhash.Hash
	Header                    []byte
	Genesis                   bool
	Registry                  registry.Ref
	RegistryV2                *registry.SnapshotRefV2 `json:",omitempty"`
	Events                    []Event
	Evidence                  []Evidence
}
type decoded struct {
	block *wire.MsgBlock
	tree  []*chainhash.Hash
	raw   [][]byte
	ids   map[chainhash.Hash]int
}

func decode(raw []byte, want chainhash.Hash, c Config) (*decoded, error) {
	if len(raw) > c.MaxBlockBytes || len(raw) < 81 {
		return nil, errors.New("block byte limit")
	}
	r := bytes.NewReader(raw)
	b := new(wire.MsgBlock)
	if e := b.Deserialize(r); e != nil {
		return nil, e
	}
	if r.Len() != 0 || b.BlockHash() != want || len(b.Transactions) == 0 {
		return nil, errors.New("block hash/encoding mismatch")
	}
	d := &decoded{block: b, ids: map[chainhash.Hash]int{}}
	for n, tx := range b.Transactions {
		if tx.SerializeSize() > c.MaxTxBytes {
			return nil, errors.New("raw transaction limit")
		}
		if e := blockchain.CheckTransactionSanity(btcutil.NewTx(tx)); e != nil {
			return nil, e
		}
		if blockchain.IsCoinBaseTx(tx) != (n == 0) {
			return nil, errors.New("invalid coinbase position")
		}
		id := tx.TxHash()
		if _, ok := d.ids[id]; ok {
			return nil, errors.New("duplicate transaction")
		}
		d.ids[id] = n
		var buf bytes.Buffer
		if e := tx.Serialize(&buf); e != nil {
			return nil, e
		}
		d.raw = append(d.raw, buf.Bytes())
	}
	d.tree = blockchain.BuildMerkleTreeStore(btcutil.NewBlock(b).Transactions(), false)
	if *d.tree[len(d.tree)-1] != b.Header.MerkleRoot {
		return nil, errors.New("full-block merkle mismatch")
	}
	return d, nil
}
func (d *decoded) evidence(hash chainhash.Hash, height int64, index int) Evidence {
	e := Evidence{TxID: d.block.Transactions[index].TxHash(), BlockHash: hash, Height: height, TxIndex: uint32(index), RawTx: bytes.Clone(d.raw[index])}
	var header bytes.Buffer
	_ = d.block.Header.Serialize(&header)
	e.Header = header.Bytes()
	width, offset, pos := (len(d.tree)+1)/2, 0, index
	for width > 1 {
		sibling := d.tree[offset+(pos^1)]
		if sibling == nil {
			sibling = d.tree[offset+pos]
		}
		e.Siblings = append(e.Siblings, *sibling)
		offset += width
		width /= 2
		pos /= 2
	}
	return e
}

// Read returns an entire block's discovery result or nil on every error. The
// source's active-chain positions are checked again after RPC reads. The next
// stage must still authenticate headers, inclusion and coverage on naxa.
func Read(ctx context.Context, s Source, index *registry.Index, c Config, height int64, previous *chainhash.Hash) (*Result, error) {
	if index == nil {
		return nil, errors.New("missing registry")
	}
	lookup := func(ctx context.Context, script []byte) (registry.Address, bool, error) {
		a, ok := index.Lookup(script)
		return a, ok, ctx.Err()
	}
	control := func(ctx context.Context, script []byte) (bool, error) { return index.Controlled(script), ctx.Err() }
	return read(ctx, s, index.Ref, nil, lookup, control, c, height, previous)
}

// ReadV2 uses a pinned DB/cache reader; errors are never treated as misses. Its
// provenance is v2 and must not be relabelled as a legacy snapshot reference.
func ReadV2(ctx context.Context, s Source, index registry.RegistryScriptReader, c Config, height int64, previous *chainhash.Hash) (*Result, error) {
	if index == nil {
		return nil, errors.New("missing registry")
	}
	ref := index.Ref()
	return read(ctx, s, registry.Ref{}, &ref, index.Lookup, index.Controlled, c, height, previous)
}
func read(ctx context.Context, s Source, ref registry.Ref, refV2 *registry.SnapshotRefV2, lookup func(context.Context, []byte) (registry.Address, bool, error), controlled func(context.Context, []byte) (bool, error), c Config, height int64, previous *chainhash.Hash) (*Result, error) {
	if height < 0 || c.MaxBlockBytes <= 0 || c.MaxBlockBytes > 4<<20 || c.MaxTxBytes <= 0 || c.MaxTxBytes > 100<<10 || c.MaxEvents <= 0 || c.MaxEvents > 4096 || c.MaxEvidenceBytes <= 0 || c.MaxEvidenceBytes > 1<<20 || c.MaxPrevBlocks <= 0 || c.MaxPrevBlocks > 128 {
		return nil, errors.New("invalid scan configuration")
	}
	genesis, e := s.Hash(ctx, 0)
	if e != nil {
		return nil, e
	}
	expectedGenesis := ref.Genesis
	if refV2 != nil {
		expectedGenesis = refV2.Manifest.Genesis
	}
	if genesis != *chaincfg.RegressionNetParams.GenesisHash || !bytes.Equal(genesis[:], expectedGenesis) {
		return nil, errors.New("wrong Bitcoin genesis")
	}
	hash, e := s.Hash(ctx, height)
	if e != nil {
		return nil, e
	}
	raw, e := s.Block(ctx, hash)
	if e != nil {
		return nil, e
	}
	d, e := decode(raw, hash, c)
	if e != nil {
		return nil, e
	}
	if height == 0 {
		if hash != genesis || previous != nil || d.block.Header.PrevBlock != (chainhash.Hash{}) {
			return nil, errors.New("invalid genesis anchor")
		}
	} else if previous == nil || d.block.Header.PrevBlock != *previous {
		return nil, errors.New("parent discontinuity")
	}
	var header bytes.Buffer
	_ = d.block.Header.Serialize(&header)
	out := &Result{Height: height, Hash: hash, Parent: d.block.Header.PrevBlock, GenesisHash: genesis, Header: header.Bytes(), Genesis: height == 0, Registry: ref, RegistryV2: refV2}
	cache := map[chainhash.Hash]*decoded{hash: d}
	sourceBytes := len(raw)
	positions := map[int64]chainhash.Hash{height: hash, 0: genesis}
	evidenceKeys := map[string]bool{}
	budget := 80
	addEvidence := func(b *decoded, h chainhash.Hash, ht int64, n int) error {
		key := fmt.Sprintf("%s/%d", h, n)
		if evidenceKeys[key] {
			return nil
		}
		v := b.evidence(h, ht, n)
		budget += len(v.RawTx) + 32*len(v.Siblings) + 156
		if budget > c.MaxEvidenceBytes {
			return errors.New("evidence budget exceeded")
		}
		evidenceKeys[key] = true
		out.Evidence = append(out.Evidence, v)
		return nil
	}
	appendEvent := func(v Event) error {
		v.Phase = "Detected"
		if len(out.Events) >= c.MaxEvents {
			return errors.New("complete event budget exceeded")
		}
		budget += len(v.Script) + 112
		if budget > c.MaxEvidenceBytes {
			return errors.New("complete event bytes exceeded")
		}
		a, ok, e := lookup(ctx, v.Script)
		if e != nil {
			return e
		}
		if ok {
			v.RegistrationID = a.ID
			v.Recipient = a.Recipient
		}
		out.Events = append(out.Events, v)
		return nil
	}
	spent := map[wire.OutPoint]bool{}
	for n, tx := range d.block.Transactions {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		relevant := false
		type previousProof struct {
			block  *decoded
			hash   chainhash.Hash
			height int64
			index  int
		}
		var previousProofs []previousProof
		if n > 0 {
			for j, in := range tx.TxIn {
				op := in.PreviousOutPoint
				if spent[op] {
					return nil, errors.New("duplicate block spend")
				}
				spent[op] = true
				pb, ph, pheight, pindex := d, hash, height, 0
				if at, ok := d.ids[op.Hash]; ok {
					if at >= n {
						return nil, errors.New("forward transaction dependency")
					}
					pindex = at
				} else {
					var loc Located
					var e error
					if contextual, ok := s.(ContextSource); ok {
						loc, e = contextual.LocateBefore(ctx, op.Hash, height, uint32(n))
					} else {
						loc, e = s.Locate(ctx, op.Hash)
					}
					if e != nil {
						return nil, fmt.Errorf("prevout unavailable: %w", e)
					}
					ph, pheight = loc.BlockHash, loc.Height
					if pheight < 0 || pheight >= height {
						return nil, errors.New("invalid previous position")
					}
					if old, ok := positions[pheight]; ok && old != ph {
						return nil, errors.New("conflicting source positions")
					}
					positions[pheight] = ph
					pb = cache[ph]
					if pb == nil {
						if len(cache)-1 >= c.MaxPrevBlocks {
							return nil, errors.New("prevout block budget exceeded")
						}
						data, e := s.Block(ctx, ph)
						if e != nil {
							return nil, e
						}
						sourceBytes += len(data)
						if sourceBytes > 8<<20 {
							return nil, errors.New("complete source cache budget exceeded")
						}
						pb, e = decode(data, ph, c)
						if e != nil {
							return nil, e
						}
						cache[ph] = pb
					}
					at, ok := pb.ids[op.Hash]
					if !ok {
						return nil, errors.New("prevout tx missing from complete block")
					}
					pindex = at
				}
				prev := pb.block.Transactions[pindex]
				if uint64(op.Index) >= uint64(len(prev.TxOut)) {
					return nil, errors.New("invalid prevout index")
				}
				previousProofs = append(previousProofs, previousProof{pb, ph, pheight, pindex})
				v := prev.TxOut[op.Index]
				isControlled, e := controlled(ctx, v.PkScript)
				if e != nil {
					return nil, e
				}
				if isControlled {
					relevant = true
					copy := op
					if e := appendEvent(Event{Kind: Input, TxID: tx.TxHash(), TxIndex: uint32(n), IOIndex: uint32(j), Previous: &copy, Script: bytes.Clone(v.PkScript), AmountSat: v.Value}); e != nil {
						return nil, e
					}
				}
			}
		}
		if height != 0 {
			for j, v := range tx.TxOut {
				isControlled, e := controlled(ctx, v.PkScript)
				if e != nil {
					return nil, e
				}
				if isControlled {
					relevant = true
					if e := appendEvent(Event{Kind: Output, TxID: tx.TxHash(), TxIndex: uint32(n), IOIndex: uint32(j), Script: bytes.Clone(v.PkScript), AmountSat: v.Value}); e != nil {
						return nil, e
					}
				}
			}
		}
		if relevant {
			for _, p := range previousProofs {
				if e := addEvidence(p.block, p.hash, p.height, p.index); e != nil {
					return nil, e
				}
			}
			if e := addEvidence(d, hash, height, n); e != nil {
				return nil, e
			}
		}
	}
	for h, want := range positions {
		got, e := s.Hash(ctx, h)
		if e != nil || got != want {
			return nil, errors.New("source changed chain during scan")
		}
	}
	return out, nil
}
