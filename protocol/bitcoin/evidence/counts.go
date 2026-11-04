package evidence

import (
	"bytes"
	"io"

	"github.com/btcsuite/btcd/wire"
)

// checkCounts bounds vector allocations before MsgTx.Deserialize. It only
// rejects counts impossible for the available bytes; btcd still owns the full
// decoder, canonical varint checks and transaction sanity rules.
func checkCounts(raw []byte) error {
	if len(raw) < 10 || len(raw) > MaxRawTxBytes {
		return ErrProof
	}
	r := bytes.NewReader(raw)
	skip := func(n uint64) error {
		if n > uint64(r.Len()) {
			return ErrProof
		}
		_, e := r.Seek(int64(n), io.SeekCurrent)
		return e
	}
	if e := skip(4); e != nil {
		return e
	}
	witness := false
	inputs, e := wire.ReadVarInt(r, 0)
	if e != nil {
		return ErrProof
	}
	if inputs == 0 {
		flag, e := r.ReadByte()
		if e != nil || flag != 1 {
			return ErrProof
		}
		witness = true
		inputs, e = wire.ReadVarInt(r, 0)
		if e != nil {
			return ErrProof
		}
	}
	if inputs == 0 || inputs > uint64(r.Len())/41 {
		return ErrProof
	}
	for i := uint64(0); i < inputs; i++ {
		if e = skip(36); e != nil {
			return e
		}
		size, e := wire.ReadVarInt(r, 0)
		if e != nil {
			return ErrProof
		}
		if e = skip(size); e != nil {
			return e
		}
		if e = skip(4); e != nil {
			return e
		}
	}
	outputs, e := wire.ReadVarInt(r, 0)
	if e != nil || outputs == 0 || outputs > uint64(r.Len())/9 {
		return ErrProof
	}
	for i := uint64(0); i < outputs; i++ {
		if e = skip(8); e != nil {
			return e
		}
		size, e := wire.ReadVarInt(r, 0)
		if e != nil {
			return ErrProof
		}
		if e = skip(size); e != nil {
			return e
		}
	}
	if witness {
		for i := uint64(0); i < inputs; i++ {
			count, e := wire.ReadVarInt(r, 0)
			if e != nil || count > uint64(r.Len()) {
				return ErrProof
			}
			for n := uint64(0); n < count; n++ {
				size, e := wire.ReadVarInt(r, 0)
				if e != nil {
					return ErrProof
				}
				if e = skip(size); e != nil {
					return e
				}
			}
		}
	}
	if e = skip(4); e != nil {
		return e
	}
	if r.Len() != 0 {
		return ErrProof
	}
	return nil
}
