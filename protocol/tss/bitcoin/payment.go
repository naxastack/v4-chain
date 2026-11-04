package bitcoin

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

const MaxMoney int64 = 21000000 * 100000000
const MaxPaymentRequestBytes = 4096

type FundingUTXO struct {
	Outpoint  wire.OutPoint
	AmountSat int64
	Script    []byte
}
type PaymentPlan struct {
	Input                        FundingUTXO
	AmountSat, FeeSat, ChangeSat int64
	recipient, change            []byte
	Tx                           *wire.MsgTx
	approvedInput                FundingUTXO
	approvedAmounts              [3]int64
}

// BuildPayment preserves the D17 fixed one-input/two-output payment contract.
// Funding existence and spending authorization belong to the caller's policy.
func BuildPayment(input FundingUTXO, recipient, change []byte, amountSat, feeSat int64) (PaymentPlan, error) {
	var p PaymentPlan
	if input.AmountSat <= 0 || input.AmountSat > MaxMoney || amountSat < 330 || amountSat > input.AmountSat || feeSat <= 0 || feeSat > input.AmountSat-amountSat || len(input.Script) == 0 || len(recipient) == 0 || len(change) == 0 || len(input.Script) > 10000 || len(recipient) > 10000 || len(change) > 10000 {
		return p, errors.New("invalid payment")
	}
	remaining := input.AmountSat - amountSat - feeSat
	if remaining < 330 {
		return p, errors.New("dust change")
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&input.Outpoint, nil, nil))
	tx.AddTxOut(wire.NewTxOut(amountSat, bytes.Clone(recipient)))
	tx.AddTxOut(wire.NewTxOut(remaining, bytes.Clone(change)))
	input.Script = bytes.Clone(input.Script)
	approved := input
	approved.Script = bytes.Clone(input.Script)
	return PaymentPlan{Input: input, AmountSat: amountSat, FeeSat: feeSat, ChangeSat: remaining, recipient: bytes.Clone(recipient), change: bytes.Clone(change), Tx: tx, approvedInput: approved, approvedAmounts: [3]int64{amountSat, feeSat, remaining}}, nil
}
func VerifyPayment(p PaymentPlan, tx *wire.MsgTx) error {
	if tx == nil || tx.Version != 2 || tx.LockTime != 0 || len(tx.TxIn) != 1 || len(tx.TxOut) != 2 || tx.TxIn[0] == nil || tx.TxOut[0] == nil || tx.TxOut[1] == nil {
		return errors.New("invalid payment shape")
	}
	if p.Input.Outpoint != p.approvedInput.Outpoint || p.Input.AmountSat != p.approvedInput.AmountSat || !bytes.Equal(p.Input.Script, p.approvedInput.Script) || len(p.approvedInput.Script) == 0 || p.approvedAmounts != ([3]int64{p.AmountSat, p.FeeSat, p.ChangeSat}) {
		return errors.New("payment approval changed")
	}
	in := tx.TxIn[0]
	if in.PreviousOutPoint != p.Input.Outpoint || in.Sequence != wire.MaxTxInSequenceNum || len(in.SignatureScript) != 0 {
		return errors.New("input changed")
	}
	if tx.TxOut[0].Value != p.AmountSat || tx.TxOut[1].Value != p.ChangeSat || !bytes.Equal(tx.TxOut[0].PkScript, p.recipient) || !bytes.Equal(tx.TxOut[1].PkScript, p.change) || p.Input.AmountSat-p.AmountSat-p.ChangeSat != p.FeeSat {
		return errors.New("outputs changed")
	}
	return nil
}
func paymentPrevouts(p PaymentPlan) *txscript.MultiPrevOutFetcher {
	return txscript.NewMultiPrevOutFetcher(map[wire.OutPoint]*wire.TxOut{p.Input.Outpoint: wire.NewTxOut(p.Input.AmountSat, p.Input.Script)})
}
func PaymentHash(p PaymentPlan) ([32]byte, error) {
	var out [32]byte
	if e := VerifyPayment(p, p.Tx); e != nil {
		return out, e
	}
	prev := paymentPrevouts(p)
	digest, e := txscript.CalcTaprootSignatureHash(txscript.NewTxSigHashes(p.Tx, prev), txscript.SigHashDefault, p.Tx, 0, prev)
	if e != nil {
		return out, e
	}
	copy(out[:], digest)
	return out, nil
}

// PaymentRequest is a public test-payment commitment, not a chain SignPermit.
// Its version fixes regtest Taproot key spending with no annex and DEFAULT hash.
type PaymentRequest struct {
	Version           uint16
	Input             FundingUTXO
	Recipient, Change []byte
	AmountSat, FeeSat int64
	UnsignedTx        []byte
}

func EncodePaymentRequest(p PaymentPlan) ([]byte, error) {
	if err := VerifyPayment(p, p.Tx); err != nil {
		return nil, err
	}
	if len(p.Tx.TxIn[0].Witness) != 0 {
		return nil, errors.New("unsigned payment has witness")
	}
	var tx bytes.Buffer
	if err := p.Tx.Serialize(&tx); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(PaymentRequest{Version: 1, Input: p.Input, Recipient: p.recipient, Change: p.change, AmountSat: p.AmountSat, FeeSat: p.FeeSat, UnsignedTx: tx.Bytes()})
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxPaymentRequestBytes {
		return nil, errors.New("payment request too large")
	}
	return raw, nil
}

// ValidatePaymentRequest rebuilds the transaction without parsing untrusted
// input counts. Only canonical bounded public bytes reach the native signer.
func ValidatePaymentRequest(raw []byte, out OutputPlan) (PaymentPlan, [32]byte, error) {
	var empty PaymentPlan
	var zero [32]byte
	fail := func() (PaymentPlan, [32]byte, error) { return empty, zero, errors.New("invalid payment request") }
	if len(raw) == 0 || len(raw) > MaxPaymentRequestBytes {
		return fail()
	}
	var r PaymentRequest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || r.Version != 1 {
		return fail()
	}
	canonical, e := json.Marshal(r)
	if e != nil || !bytes.Equal(canonical, raw) {
		return fail()
	}
	taproot := func(s []byte) bool { return len(s) == 34 && s[0] == 0x51 && s[1] == 0x20 }
	if !taproot(out.Script) || !taproot(r.Recipient) || !bytes.Equal(r.Input.Script, out.Script) || !bytes.Equal(r.Change, out.Script) || r.Input.Outpoint.Hash == ([32]byte{}) || len(r.UnsignedTx) > 512 {
		return fail()
	}
	p, e := BuildPayment(r.Input, r.Recipient, r.Change, r.AmountSat, r.FeeSat)
	if e != nil {
		return fail()
	}
	var tx bytes.Buffer
	if p.Tx.Serialize(&tx) != nil || !bytes.Equal(tx.Bytes(), r.UnsignedTx) {
		return fail()
	}
	hash, e := PaymentHash(p)
	if e != nil {
		return fail()
	}
	return p, hash, nil
}

// VerifySignedPayment executes the exact committed transaction in btcd's
// script engine. It does not assert that the supplied test prevout is unspent.
func VerifySignedPayment(raw []byte, out OutputPlan, signature []byte) error {
	p, _, e := ValidatePaymentRequest(raw, out)
	if e != nil {
		return e
	}
	if len(signature) != 64 {
		return errors.New("invalid default signature size")
	}
	p.Tx.TxIn[0].Witness = wire.TxWitness{bytes.Clone(signature)}
	prev := paymentPrevouts(p)
	vm, e := txscript.NewEngine(p.Input.Script, p.Tx, 0, txscript.StandardVerifyFlags, nil, txscript.NewTxSigHashes(p.Tx, prev), p.Input.AmountSat, prev)
	if e != nil {
		return e
	}
	return vm.Execute()
}
