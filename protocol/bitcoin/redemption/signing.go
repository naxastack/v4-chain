package redemption

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

// SigningContract is the complete public payment contract, not signing authority.
// Hosts must independently authenticate a committed SignPermit before execution.
type SigningContract struct {
	Version uint16
	Request Request
	Plan    Plan
}
type SignedTransaction struct {
	Raw         []byte
	TxID, WTxID chainhash.Hash
}

func ValidateSigningContract(c SigningContract) error {
	if c.Version != 2 || c.Request.ID != RequestID(c.Request) {
		return ErrInvalid
	}
	return ValidateUnsignedPlan(c.Request, c.Plan)
}
func InputDigest(c SigningContract, index uint32) ([32]byte, error) {
	var zero [32]byte
	if ValidateSigningContract(c) != nil || int(index) >= len(c.Plan.Inputs) {
		return zero, ErrInvalid
	}
	digests, e := SigningDigests(c.Request, c.Plan)
	if e != nil {
		return zero, e
	}
	return digests[index], nil
}
func VerifySignedTransaction(c SigningContract, raw []byte) (SignedTransaction, error) {
	var result SignedTransaction
	if ValidateSigningContract(c) != nil || len(raw) == 0 || len(raw) > 8192 {
		return result, ErrInvalid
	}
	// The validated template fixes all counts, script lengths and transaction
	// bytes. Never deserialize attacker-supplied counts: wire's general
	// decoder may preallocate far more than the bounded raw message size.
	unsigned := c.Plan.UnsignedTx
	prefixLen := len(unsigned) - 2
	count := len(c.Plan.Inputs)
	if len(unsigned) < 8 || len(raw) != len(unsigned)+2+66*count || !bytes.Equal(raw[:4], unsigned[:4]) || raw[4] != 0 || raw[5] != 1 || !bytes.Equal(raw[6:prefixLen], unsigned[4:len(unsigned)-4]) || !bytes.Equal(raw[len(raw)-4:], unsigned[len(unsigned)-4:]) {
		return result, ErrConflict
	}
	var tx wire.MsgTx
	if tx.Deserialize(bytes.NewReader(unsigned)) != nil || len(tx.TxIn) != count {
		return result, ErrState
	}
	for i := 0; i < count; i++ {
		offset := prefixLen + 66*i
		if raw[offset] != 1 || raw[offset+1] != 64 {
			return result, ErrInvalid
		}
		tx.TxIn[i].Witness = wire.TxWitness{bytes.Clone(raw[offset+2 : offset+66])}
	}
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	for _, u := range c.Plan.Inputs {
		fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	}
	hashes := txscript.NewTxSigHashes(&tx, fetch)
	for i, u := range c.Plan.Inputs {
		engine, e := txscript.NewEngine(u.Script, &tx, i, txscript.StandardVerifyFlags, nil, hashes, int64(u.AmountSat), fetch)
		if e != nil {
			return result, e
		}
		if e = engine.Execute(); e != nil {
			return result, e
		}
	}
	return SignedTransaction{Raw: bytes.Clone(raw), TxID: tx.TxHash(), WTxID: tx.WitnessHash()}, nil
}
