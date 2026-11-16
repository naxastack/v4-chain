// Package facts separates permanent observed output identity from historical
// positions and current-branch references. It has no mint or balance authority.
package facts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrFact = errors.New("observed fact or current position is inconsistent")

type Identity struct {
	Genesis, TxID chainhash.Hash
	Vout          uint32
	Script        []byte
	AmountSat     int64
}
type Location struct {
	Hash, TxID chainhash.Hash
	Height     int64
	TxIndex    uint32
}
type Spend struct {
	Location   Location
	InputIndex uint32
}
type View struct {
	Identity *Identity
	Position *Location
	SpentBy  *Spend
}

func identityKey(g chainhash.Hash, op wire.OutPoint) []byte {
	return []byte(fmt.Sprintf("facts/v1/outpoint/%s/%s/%010d", g, op.Hash, op.Index))
}
func currentKey(g chainhash.Hash, op wire.OutPoint) []byte {
	return []byte(fmt.Sprintf("facts/v1/current/%s/%s/%010d", g, op.Hash, op.Index))
}
func spentKey(g chainhash.Hash, op wire.OutPoint) []byte {
	return []byte(fmt.Sprintf("facts/v1/spentby/%s/%s/%010d", g, op.Hash, op.Index))
}
func positionKey(g, hash chainhash.Hash, index uint32, txid chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("facts/v1/position/%s/%s/%010d/%s", g, hash, index, txid))
}
func spendPositionKey(g chainhash.Hash, v Spend) []byte {
	return []byte(fmt.Sprintf("facts/v1/spend/%s/%s/%010d/%010d", g, v.Location.Hash, v.Location.TxIndex, v.InputIndex))
}
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return ErrFact
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return ErrFact
	}
	return nil
}
func immutable(tx *store.Tx, key []byte, v any) error {
	body, e := json.Marshal(v)
	if e != nil {
		return e
	}
	prior, e := tx.Get(key)
	if e != nil {
		return e
	}
	if prior != nil {
		if !bytes.Equal(prior, body) {
			return ErrFact
		}
		return nil
	}
	return tx.Put(key, body)
}
func put(tx *store.Tx, key []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return tx.Put(key, b)
}
func selected(hashes []chainhash.Hash, l Location) bool {
	return l.Height >= 0 && l.Height < int64(len(hashes)) && hashes[l.Height] == l.Hash
}
func readLocation(r interface{ Get([]byte) ([]byte, error) }, g chainhash.Hash, l Location) (*wire.MsgTx, error) {
	if l.Height < 0 || l.Height >= history.MaxBlocks {
		return nil, ErrFact
	}
	raw, e := r.Get(positionKey(g, l.Hash, l.TxIndex, l.TxID))
	if e != nil {
		return nil, e
	}
	var proof scan.Evidence
	if e = decode(raw, &proof); e != nil {
		return nil, e
	}
	if proof.Height != l.Height || proof.BlockHash != l.Hash || proof.TxIndex != l.TxIndex || proof.TxID != l.TxID || len(proof.RawTx) > scan.DefaultConfig().MaxTxBytes {
		return nil, ErrFact
	}
	reader := bytes.NewReader(proof.RawTx)
	var tx wire.MsgTx
	if e = tx.Deserialize(reader); e != nil || reader.Len() != 0 || tx.TxHash() != l.TxID {
		return nil, ErrFact
	}
	return &tx, nil
}
func stageIdentity(tx *store.Tx, g chainhash.Hash, op wire.OutPoint, script []byte, amount int64) error {
	if (!txscript.IsPayToWitnessPubKeyHash(script) && !txscript.IsPayToTaproot(script)) || amount < 0 || amount > 2100000000000000 {
		return ErrFact
	}
	return immutable(tx, identityKey(g, op), Identity{Genesis: g, TxID: op.Hash, Vout: op.Index, Script: script, AmountSat: amount})
}
func stageCurrent(tx *store.Tx, g chainhash.Hash, op wire.OutPoint, l Location, hashes []chainhash.Hash) error {
	raw, e := tx.Get(currentKey(g, op))
	if e != nil {
		return e
	}
	if raw != nil {
		var prior Location
		if e = decode(raw, &prior); e != nil {
			return e
		}
		if selected(hashes, prior) && prior != l {
			return ErrFact
		}
	}
	return put(tx, currentKey(g, op), l)
}

type verifiedProof struct {
	proof scan.Evidence
	tx    *wire.MsgTx
}

func proofKey(hash chainhash.Hash, index uint32) string { return fmt.Sprintf("%s/%d", hash, index) }

// Stage is called in the same transaction as complete source facts and task
// progress. It rechecks evidence against whole retained blocks, not just branch
// hashes, and verifies event amount/script/prevout against those transactions.
func Stage(tx *store.Tx, r *scan.Result) error {
	if tx == nil || r == nil {
		return store.ErrConfig
	}
	if e := safety.Check(tx); e != nil {
		return e
	}
	hashes, e := history.Selected(tx)
	if e != nil {
		return e
	}
	if r.GenesisHash != *chaincfg.RegressionNetParams.GenesisHash || r.Height < 0 || r.Height >= int64(len(hashes)) || hashes[r.Height] != r.Hash || r.Genesis != (r.Height == 0) || (r.Genesis && len(r.Events) != 0) {
		return ErrFact
	}
	if (r.Height == 0 && r.Parent != (chainhash.Hash{})) || (r.Height > 0 && r.Parent != hashes[r.Height-1]) {
		return ErrFact
	}
	cfg := scan.DefaultConfig()
	if len(r.Events) > cfg.MaxEvents {
		return store.ErrBudget
	}
	budget := 80
	for _, event := range r.Events {
		budget += len(event.Script) + 112
		if budget > cfg.MaxEvidenceBytes {
			return store.ErrBudget
		}
	}
	groups := make(map[chainhash.Hash][]scan.Evidence)
	for _, proof := range r.Evidence {
		if len(proof.RawTx) > cfg.MaxTxBytes {
			return store.ErrBudget
		}
		budget += len(proof.RawTx) + 32*len(proof.Siblings) + 156
		if budget > cfg.MaxEvidenceBytes {
			return store.ErrBudget
		}
		if proof.Height < 0 || proof.Height > r.Height || proof.Height >= int64(len(hashes)) || hashes[proof.Height] != proof.BlockHash {
			return ErrFact
		}
		groups[proof.BlockHash] = append(groups[proof.BlockHash], proof)
	}
	raw, e := history.ReadBlockFrom(tx, r.Hash)
	if e != nil {
		return e
	}
	var block wire.MsgBlock
	if e = block.Deserialize(bytes.NewReader(raw)); e != nil {
		return e
	}
	var header bytes.Buffer
	_ = block.Header.Serialize(&header)
	if !bytes.Equal(header.Bytes(), r.Header) {
		return ErrFact
	}
	sourceBytes := len(raw)
	proofs := make(map[string]verifiedProof)
	byID := make(map[chainhash.Hash][]verifiedProof)
	for hash, group := range groups {
		data := raw
		if hash != r.Hash {
			data, e = history.ReadBlockFrom(tx, hash)
			if e != nil {
				return e
			}
			sourceBytes += len(data)
		}
		if sourceBytes > 8<<20 {
			return store.ErrBudget
		}
		if e = scan.CheckEvidenceBlock(data, hash, group[0].Height, group); e != nil {
			return e
		}
		for _, proof := range group {
			k := proofKey(proof.BlockHash, proof.TxIndex)
			if _, exists := proofs[k]; exists {
				return ErrFact
			}
			var decoded wire.MsgTx
			if e = decoded.Deserialize(bytes.NewReader(proof.RawTx)); e != nil {
				return e
			}
			proofs[k] = verifiedProof{proof: proof, tx: &decoded}
			byID[proof.TxID] = append(byID[proof.TxID], proofs[k])
			if e = immutable(tx, positionKey(r.GenesisHash, proof.BlockHash, proof.TxIndex, proof.TxID), proof); e != nil {
				return e
			}
		}
	}
	for _, event := range r.Events {
		if event.Phase != "Detected" || (event.Kind != scan.Input && event.Kind != scan.Output) {
			return ErrFact
		}
		current, ok := proofs[proofKey(r.Hash, event.TxIndex)]
		if !ok || current.proof.TxID != event.TxID {
			return ErrFact
		}
		location := Location{Hash: r.Hash, Height: r.Height, TxIndex: event.TxIndex, TxID: event.TxID}
		if event.Kind == scan.Output {
			if event.Previous != nil || uint64(event.IOIndex) >= uint64(len(current.tx.TxOut)) {
				return ErrFact
			}
			output := current.tx.TxOut[event.IOIndex]
			if output.Value != event.AmountSat || !bytes.Equal(output.PkScript, event.Script) {
				return ErrFact
			}
			op := wire.OutPoint{Hash: event.TxID, Index: event.IOIndex}
			if e = stageIdentity(tx, r.GenesisHash, op, event.Script, event.AmountSat); e != nil {
				return e
			}
			if e = stageCurrent(tx, r.GenesisHash, op, location, hashes); e != nil {
				return e
			}
			continue
		}
		if event.Previous == nil || uint64(event.IOIndex) >= uint64(len(current.tx.TxIn)) || current.tx.TxIn[event.IOIndex].PreviousOutPoint != *event.Previous {
			return ErrFact
		}
		var previous verifiedProof
		matches := 0
		for _, p := range byID[event.Previous.Hash] {
			if p.proof.Height < r.Height || (p.proof.BlockHash == r.Hash && p.proof.TxIndex < event.TxIndex) {
				previous = p
				matches++
			}
		}
		if matches != 1 || uint64(event.Previous.Index) >= uint64(len(previous.tx.TxOut)) {
			return ErrFact
		}
		output := previous.tx.TxOut[event.Previous.Index]
		if output.Value != event.AmountSat || !bytes.Equal(output.PkScript, event.Script) {
			return ErrFact
		}
		if e = stageIdentity(tx, r.GenesisHash, *event.Previous, event.Script, event.AmountSat); e != nil {
			return e
		}
		previousLocation := Location{Hash: previous.proof.BlockHash, Height: previous.proof.Height, TxIndex: previous.proof.TxIndex, TxID: previous.proof.TxID}
		if e = stageCurrent(tx, r.GenesisHash, *event.Previous, previousLocation, hashes); e != nil {
			return e
		}
		spend := Spend{Location: location, InputIndex: event.IOIndex}
		prior, e := tx.Get(spentKey(r.GenesisHash, *event.Previous))
		if e != nil {
			return e
		}
		if prior != nil {
			var old Spend
			if e = decode(prior, &old); e != nil {
				return e
			}
			if selected(hashes, old.Location) && old != spend {
				return ErrFact
			}
		}
		if e = immutable(tx, spendPositionKey(r.GenesisHash, spend), struct {
			Previous wire.OutPoint
			Spend    Spend
		}{*event.Previous, spend}); e != nil {
			return e
		}
		if e = put(tx, spentKey(r.GenesisHash, *event.Previous), spend); e != nil {
			return e
		}
	}
	return nil
}

// Lookup resolves pointers against the same transaction's selected history.
// Rewinding that prefix immediately severs orphan usability without deleting
// permanent identities, proofs, spends or historical references.
func Lookup(db *store.Store, g chainhash.Hash, op wire.OutPoint) (View, error) {
	var out View
	if db == nil {
		return out, store.ErrConfig
	}
	e := db.View(func(v store.View) error {
		if e := safety.Check(v); e != nil {
			return e
		}
		hashes, e := history.Selected(v)
		if e != nil {
			return e
		}
		raw, e := v.Get(identityKey(g, op))
		if e != nil || raw == nil {
			return e
		}
		var identity Identity
		if e = decode(raw, &identity); e != nil {
			return e
		}
		if identity.Genesis != g || identity.TxID != op.Hash || identity.Vout != op.Index {
			return ErrFact
		}
		out.Identity = &identity
		raw, e = v.Get(currentKey(g, op))
		if e != nil {
			return e
		}
		if raw != nil {
			var l Location
			if e = decode(raw, &l); e != nil {
				return e
			}
			if l.TxID != op.Hash {
				return ErrFact
			}
			if selected(hashes, l) {
				tx, e := readLocation(v, g, l)
				if e != nil {
					return e
				}
				if uint64(op.Index) >= uint64(len(tx.TxOut)) || tx.TxOut[op.Index].Value != identity.AmountSat || !bytes.Equal(tx.TxOut[op.Index].PkScript, identity.Script) {
					return ErrFact
				}
				out.Position = &l
			}
		}
		raw, e = v.Get(spentKey(g, op))
		if e != nil {
			return e
		}
		if raw != nil {
			var s Spend
			if e = decode(raw, &s); e != nil {
				return e
			}
			if selected(hashes, s.Location) {
				tx, e := readLocation(v, g, s.Location)
				if e != nil {
					return e
				}
				if uint64(s.InputIndex) >= uint64(len(tx.TxIn)) || tx.TxIn[s.InputIndex].PreviousOutPoint != op {
					return ErrFact
				}
				out.SpentBy = &s
			}
		}
		return nil
	})
	return out, e
}
