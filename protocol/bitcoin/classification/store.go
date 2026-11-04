package classification

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const Prefix = "btc/classification/v1/"

type PositionRef struct {
	Evidence evidence.Ref
	Height   uint32
}
type OutputFact struct {
	Outpoint  Outpoint
	AmountSat int64
	Script    []byte
	Positions []PositionRef
}
type SpendFact struct {
	Outpoint   Outpoint
	Evidence   evidence.Ref
	InputIndex uint32
}
type Effects struct {
	Outputs []OutputFact
	Spends  []SpendFact
}
type FactLimits struct {
	MaxRecords, MaxBytes    uint64
	MaxPositions, MaxSpends uint32
}

func DefaultFactLimits() FactLimits { return FactLimits{65536, 32 << 20, 8, 8} }
func (l FactLimits) Validate() error {
	if l.MaxRecords == 0 || l.MaxRecords > 65536 || l.MaxBytes == 0 || l.MaxBytes > 32<<20 || l.MaxPositions == 0 || l.MaxPositions > 8 || l.MaxSpends == 0 || l.MaxSpends > 8 {
		return ErrConfig
	}
	return nil
}

type factUsage struct{ Records, Bytes uint64 }

var usageKey = []byte(Prefix + "usage")

type Getter interface{ Get([]byte) ([]byte, error) }

func OutpointKey(p Outpoint) []byte {
	b := append([]byte{}, p.Genesis[:]...)
	b = append(b, p.TxID[:]...)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], p.Vout)
	return append(b, n[:]...)
}
func factKey(kind string, p Outpoint) []byte {
	return append([]byte(Prefix+kind+"/"), OutpointKey(p)...)
}
func decodeFact(b []byte, v any) error {
	if len(b) == 0 || len(b) > 1<<20 {
		return ErrState
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return ErrState
	}
	return nil
}
func BuildEffects(tx *wire.MsgTx, ref evidence.Ref, height uint32, l Limits) (Effects, error) {
	var e Effects
	if ref.Genesis != *chaincfg.RegressionNetParams.GenesisHash || ref.TxID == (chainhash.Hash{}) || ref.BlockHash == (chainhash.Hash{}) {
		return e, ErrMaterial
	}
	if err := validateTx(tx, l); err != nil {
		return e, err
	}
	if tx.TxHash() != ref.TxID {
		return e, ErrMaterial
	}
	for i, o := range tx.TxOut {
		e.Outputs = append(e.Outputs, OutputFact{Outpoint{ref.Genesis, ref.TxID, uint32(i)}, o.Value, bytes.Clone(o.PkScript), []PositionRef{{ref, height}}})
	}
	if !blockchain.IsCoinBaseTx(tx) {
		for i, in := range tx.TxIn {
			p := in.PreviousOutPoint
			e.Spends = append(e.Spends, SpendFact{Outpoint{ref.Genesis, p.Hash, p.Index}, ref, uint32(i)})
		}
	}
	return e, nil
}
func LoadOutput(r Getter, p Outpoint) (OutputFact, bool, error) {
	var out OutputFact
	b, err := r.Get(factKey("output", p))
	if err != nil || b == nil {
		return out, false, err
	}
	if decodeFact(b, &out) != nil || out.Outpoint != p || len(out.Positions) == 0 || len(out.Positions) > 8 || out.AmountSat < 0 || out.AmountSat > MaxMoneySat {
		return out, false, ErrState
	}
	return out, true, nil
}
func LoadSpendRefs(r Getter, p Outpoint) ([]SpendFact, error) {
	b, err := r.Get(factKey("spend", p))
	if err != nil || b == nil {
		return nil, err
	}
	var out []SpendFact
	if decodeFact(b, &out) != nil || len(out) == 0 || len(out) > 8 {
		return nil, ErrState
	}
	for _, s := range out {
		if s.Outpoint != p {
			return nil, ErrState
		}
	}
	return out, nil
}

// ApplyEffects requires a transaction-local writer. An error MUST discard the
// entire host transaction, including evidence stored before this function.
// These are provenance facts, not reserve contributions or mint permissions.
func ApplyEffects(w kv.Writer, e Effects, l FactLimits) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if len(e.Outputs) > 64 || len(e.Spends) > 16 {
		return ErrBudget
	}
	var usage factUsage
	b, err := w.Get(usageKey)
	if err != nil {
		return err
	}
	if b != nil && decodeFact(b, &usage) != nil {
		return ErrState
	}
	if usage.Records > l.MaxRecords || usage.Bytes > l.MaxBytes {
		return ErrState
	}
	put := func(key []byte, value any) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		old, err := w.Get(key)
		if err != nil {
			return err
		}
		if bytes.Equal(old, raw) {
			return nil
		}
		if uint64(len(old)) > usage.Bytes {
			return ErrState
		}
		usage.Bytes -= uint64(len(old))
		usage.Bytes += uint64(len(raw))
		if old == nil {
			usage.Records++
		}
		if usage.Records > l.MaxRecords || usage.Bytes > l.MaxBytes {
			return ErrBudget
		}
		return w.Put(key, raw)
	}
	for _, out := range e.Outputs {
		if len(out.Positions) != 1 || out.AmountSat < 0 || out.AmountSat > MaxMoneySat || len(out.Script) > 10000 || out.Outpoint.Genesis != *chaincfg.RegressionNetParams.GenesisHash || out.Positions[0].Evidence.TxID != out.Outpoint.TxID || out.Positions[0].Evidence.Genesis != out.Outpoint.Genesis {
			return ErrMaterial
		}
		old, found, err := LoadOutput(w, out.Outpoint)
		if err != nil {
			return err
		}
		if found {
			if old.AmountSat != out.AmountSat || !bytes.Equal(old.Script, out.Script) {
				return ErrState
			}
			seen := false
			for _, p := range old.Positions {
				if p.Evidence == out.Positions[0].Evidence {
					if p.Height != out.Positions[0].Height {
						return ErrState
					}
					seen = true
				}
			}
			if !seen {
				if uint32(len(old.Positions)) >= l.MaxPositions {
					return ErrBudget
				}
				old.Positions = append(old.Positions, out.Positions[0])
			}
			out = old
		}
		if err = put(factKey("output", out.Outpoint), out); err != nil {
			return err
		}
	}
	for _, s := range e.Spends {
		if s.Outpoint.Genesis != *chaincfg.RegressionNetParams.GenesisHash || s.Evidence.Genesis != s.Outpoint.Genesis || s.Evidence.BlockHash == (chainhash.Hash{}) || s.InputIndex >= 16 {
			return ErrMaterial
		}
		old, err := LoadSpendRefs(w, s.Outpoint)
		if err != nil {
			return err
		}
		seen := false
		for _, x := range old {
			if x == s {
				seen = true
			}
		}
		if !seen {
			if uint32(len(old)) >= l.MaxSpends {
				return ErrBudget
			}
			old = append(old, s)
		}
		if err = put(factKey("spend", s.Outpoint), old); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(usage)
	if err != nil {
		return err
	}
	return w.Put(usageKey, raw)
}

// FindKnownSpend rechecks candidate provenance and selected-chain membership.
// Actual position is still the proposal host's responsibility. Missing positive
// evidence never proves that an outpoint is unspent.
func FindKnownSpend(r Getter, h evidence.HeaderReader, cfg evidence.Config, p Outpoint) ([]SpendFact, error) {
	refs, err := LoadSpendRefs(r, p)
	if err != nil {
		return nil, err
	}
	var result []SpendFact
	for _, s := range refs {
		c, found, err := evidence.LoadCandidate(r, h, cfg, s.Evidence)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, ErrState
		}
		head, err := h.Lookup(s.Evidence.BlockHash)
		if err != nil {
			return nil, err
		}
		if !head.Canonical || !head.Ready {
			continue
		}
		var tx wire.MsgTx
		rd := bytes.NewReader(c.NonWitnessTx())
		if tx.Deserialize(rd) != nil || rd.Len() != 0 || int(s.InputIndex) >= len(tx.TxIn) {
			return nil, ErrState
		}
		in := tx.TxIn[s.InputIndex].PreviousOutPoint
		if in.Hash != p.TxID || in.Index != p.Vout {
			return nil, ErrState
		}
		result = append(result, s)
	}
	return result, nil
}
