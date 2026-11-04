// Package blockwire walks Bitcoin wire bytes without expanding transaction
// vectors. It reuses btcd's canonical CompactSize and header implementations.
// Encoding is checked, not script execution, UTXOs, PoW or chain membership.
package blockwire

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"io"
)

const MaxBlockBytes = 4_000_000

var ErrEncoding = errors.New("invalid bounded Bitcoin encoding")

// Transaction contains no borrowed buffers or witness objects.
type Transaction struct {
	Index  uint32
	ID     chainhash.Hash
	Digest [32]byte
	Size   uint32
}
type cursor struct {
	raw []byte
	r   *bytes.Reader
}

func (c cursor) position() int { return len(c.raw) - c.r.Len() }
func (c cursor) skip(n uint64) error {
	if n > uint64(c.r.Len()) {
		return io.ErrUnexpectedEOF
	}
	_, e := c.r.Seek(int64(n), io.SeekCurrent)
	return e
}
func (c cursor) vector(min uint64) (uint64, error) {
	n, e := wire.ReadVarInt(c.r, 0)
	if e != nil {
		return 0, e
	}
	if n > uint64(c.r.Len())/min {
		return 0, ErrEncoding
	}
	return n, nil
}
func (c cursor) script() error {
	n, e := wire.ReadVarInt(c.r, 0)
	if e != nil {
		return e
	}
	return c.skip(n)
}

// Follow evidence/checkCounts' available-byte guards; hash non-witness fragments
// directly rather than allocating decoded vectors.
func (c cursor) scanTransaction() (Transaction, error) {
	var tx Transaction
	start := c.position()
	if e := c.skip(4); e != nil {
		return tx, e
	}
	bodyStart := c.position()
	inputs, e := c.vector(41)
	if e != nil {
		return tx, e
	}
	witness := inputs == 0
	if witness {
		flag, e := c.r.ReadByte()
		if e != nil || flag != 1 {
			return tx, ErrEncoding
		}
		bodyStart = c.position()
		inputs, e = c.vector(41)
		if e != nil {
			return tx, e
		}
	}
	if inputs == 0 {
		return tx, ErrEncoding
	}
	for i := uint64(0); i < inputs; i++ {
		if e = c.skip(36); e != nil {
			return tx, e
		}
		if e = c.script(); e != nil {
			return tx, e
		}
		if e = c.skip(4); e != nil {
			return tx, e
		}
	}
	outputs, e := c.vector(9)
	if e != nil || outputs == 0 {
		return tx, ErrEncoding
	}
	for i := uint64(0); i < outputs; i++ {
		if e = c.skip(8); e != nil {
			return tx, e
		}
		if e = c.script(); e != nil {
			return tx, e
		}
	}
	bodyEnd := c.position()
	hasWitness := false
	if witness {
		for i := uint64(0); i < inputs; i++ {
			count, e := c.vector(1)
			if e != nil {
				return tx, e
			}
			hasWitness = hasWitness || count != 0
			for j := uint64(0); j < count; j++ {
				if e = c.script(); e != nil {
					return tx, e
				}
			}
		}
		if !hasWitness {
			return tx, ErrEncoding
		}
	}
	lock := c.position()
	if e = c.skip(4); e != nil {
		return tx, e
	}
	h := sha256.New()
	_, _ = h.Write(c.raw[start : start+4])
	_, _ = h.Write(c.raw[bodyStart:bodyEnd])
	_, _ = h.Write(c.raw[lock : lock+4])
	h.Sum(tx.Digest[:0])
	tx.ID = chainhash.Hash(sha256.Sum256(tx.Digest[:]))
	tx.Size = uint32(8 + bodyEnd - bodyStart)
	return tx, nil
}

// Scan visits actual leaf order. Callers must discard partial output on error.
func Scan(raw []byte, visit func(Transaction) error) (wire.BlockHeader, uint32, error) {
	var header wire.BlockHeader
	if len(raw) < 81 || len(raw) > MaxBlockBytes {
		return header, 0, ErrEncoding
	}
	c := cursor{raw, bytes.NewReader(raw)}
	if e := header.Deserialize(c.r); e != nil {
		return header, 0, e
	}
	// A nonempty input and output require at least 60 encoded bytes per tx.
	count, e := c.vector(60)
	if e != nil || count == 0 {
		return header, 0, ErrEncoding
	}
	for i := uint64(0); i < count; i++ {
		tx, e := c.scanTransaction()
		if e != nil {
			return header, 0, e
		}
		tx.Index = uint32(i)
		if visit != nil {
			if e = visit(tx); e != nil {
				return header, 0, e
			}
		}
	}
	if c.r.Len() != 0 {
		return header, 0, ErrEncoding
	}
	return header, uint32(count), nil
}

// ValidateTransaction checks bytes before upstream btcd vector allocation.
func ValidateTransaction(raw []byte) error {
	if len(raw) < 60 || len(raw) > MaxBlockBytes {
		return ErrEncoding
	}
	c := cursor{raw, bytes.NewReader(raw)}
	if _, e := c.scanTransaction(); e != nil {
		return e
	}
	if c.r.Len() != 0 {
		return ErrEncoding
	}
	return nil
}
