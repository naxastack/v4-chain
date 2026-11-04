package bitcoinregtest

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
)

type Funding struct {
	UTXO                                  bitcoin.FundingUTXO
	Address                               string
	HeightBefore, HeightAfter             int64
	BeforeConfirmation, AfterConfirmation json.RawMessage
}
type Receipt struct {
	Funding                                                                                Funding
	TxID, RawTx, Digest                                                                    string
	Before, RecipientAfter, ChangeAfter                                                    json.RawMessage
	HeightBefore, HeightAfter, Confirmations                                               int64
	BlockHash                                                                              string
	InputSat, RecipientSat, ChangeSat, FeeSat                                              int64
	InputSpent, BadWitnessRejected, GoodWitnessAccepted, DuplicateSafe, BroadcastRecovered bool
}

func Script(address string) ([]byte, error) {
	a, e := btcutil.DecodeAddress(address, &chaincfg.RegressionNetParams)
	if e != nil || !a.IsForNet(&chaincfg.RegressionNetParams) {
		return nil, ErrRegtest
	}
	return txscript.PayToAddrScript(a)
}
func Mine(ctx context.Context, c RPC, address string, n int) error {
	var hashes []string
	if n < 1 || n > 101 {
		return ErrRegtestConfig
	}
	if e := c.Call(ctx, "generatetoaddress", []string{strconv.Itoa(n), address}, &hashes); e != nil {
		return e
	}
	if len(hashes) != n {
		return ErrRegtest
	}
	return nil
}
func Height(ctx context.Context, c RPC) (int64, error) {
	var n int64
	e := c.Call(ctx, "getblockcount", nil, &n)
	return n, e
}
func QueryUTXO(ctx context.Context, c RPC, o wire.OutPoint) (json.RawMessage, error) {
	var raw json.RawMessage
	e := c.Call(ctx, "gettxout", []string{o.Hash.String(), strconv.FormatUint(uint64(o.Index), 10), "true"}, &raw)
	return raw, e
}
func CheckUTXO(raw json.RawMessage, amount int64, script []byte, minConfirmations int64) error {
	var v struct {
		Value         json.RawMessage
		Confirmations int64
		Script        struct{ Hex string } `json:"scriptPubKey"`
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &v) != nil || v.Confirmations < minConfirmations {
		return ErrRegtest
	}
	sat, e := parseSatoshi(v.Value)
	if e != nil || sat != amount || v.Script.Hex != hex.EncodeToString(script) {
		return ErrRegtest
	}
	return nil
}
func FetchTx(ctx context.Context, c RPC, id string) (*wire.MsgTx, error) {
	var text string
	if e := c.Call(ctx, "getrawtransaction", []string{id, "false"}, &text); e != nil {
		return nil, e
	}
	raw, e := hex.DecodeString(text)
	if e != nil || len(raw) > 100000 {
		return nil, ErrRegtest
	}
	tx := wire.NewMsgTx(2)
	r := bytes.NewReader(raw)
	if tx.Deserialize(r) != nil || r.Len() != 0 || tx.TxHash().String() != id {
		return nil, ErrRegtest
	}
	return tx, nil
}
func FundAddress(ctx context.Context, c RPC, miner, address string) (Funding, error) {
	r := Funding{Address: address}
	var e error
	r.HeightBefore, e = Height(ctx, c)
	if e != nil {
		return r, e
	}
	var id string
	if e = c.Call(ctx, "sendtoaddress", []string{address, "0.00100000"}, &id); e != nil {
		return r, e
	}
	tx, e := FetchTx(ctx, c, id)
	if e != nil {
		return r, e
	}
	script, e := Script(address)
	if e != nil {
		return r, e
	}
	found := -1
	for i, v := range tx.TxOut {
		if v.Value == 100000 && bytes.Equal(v.PkScript, script) {
			if found >= 0 {
				return r, ErrRegtest
			}
			found = i
		}
	}
	if found < 0 {
		return r, ErrRegtest
	}
	r.UTXO = bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: tx.TxHash(), Index: uint32(found)}, AmountSat: 100000, Script: script}
	r.BeforeConfirmation, e = QueryUTXO(ctx, c, r.UTXO.Outpoint)
	if e != nil {
		return r, e
	}
	if CheckUTXO(r.BeforeConfirmation, 100000, script, 0) != nil {
		return r, ErrRegtest
	}
	var before struct{ Confirmations int64 }
	if json.Unmarshal(r.BeforeConfirmation, &before) != nil || before.Confirmations != 0 {
		return r, ErrRegtest
	}
	if e = Mine(ctx, c, miner, 1); e != nil {
		return r, e
	}
	r.HeightAfter, e = Height(ctx, c)
	if e != nil {
		return r, e
	}
	if r.HeightAfter != r.HeightBefore+1 {
		return r, ErrRegtest
	}
	r.AfterConfirmation, e = QueryUTXO(ctx, c, r.UTXO.Outpoint)
	if e != nil {
		return r, e
	}
	return r, CheckUTXO(r.AfterConfirmation, 100000, script, 1)
}
func serialize(tx *wire.MsgTx) (string, error) {
	var b bytes.Buffer
	if e := tx.Serialize(&b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b.Bytes()), nil
}
func MempoolAccept(ctx context.Context, c RPC, raw string) (bool, error) {
	encoded, _ := json.Marshal([]string{raw})
	var results []struct{ Allowed bool }
	if e := c.Call(ctx, "testmempoolaccept", []string{string(encoded)}, &results); e != nil {
		return false, e
	}
	if len(results) != 1 {
		return false, ErrRegtest
	}
	return results[0].Allowed, nil
}

// BroadcastExact never creates a replacement payment after an unknown response.
func BroadcastExact(ctx context.Context, c RPC, tx *wire.MsgTx) (string, bool, error) {
	raw, e := serialize(tx)
	if e != nil {
		return "", false, e
	}
	expected := tx.TxHash().String()
	var id string
	e = c.Call(ctx, "sendrawtransaction", []string{raw}, &id)
	recovered := false
	if e != nil {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if !errors.Is(e, ErrCoreRPC) {
			return "", false, e
		}
		stored, queryErr := FetchTx(ctx, c, expected)
		if queryErr != nil {
			return "", false, e
		}
		got, queryErr := serialize(stored)
		if queryErr != nil || got != raw {
			return "", false, ErrRegtest
		}
		id = expected
		recovered = true
	}
	if id != expected {
		return "", false, ErrRegtest
	}
	return id, recovered, nil
}
func PayAndVerify(ctx context.Context, c RPC, miner string, f Funding, p bitcoin.PaymentPlan, signature []byte) (Receipt, error) {
	r := Receipt{Funding: f, InputSat: p.Input.AmountSat, RecipientSat: p.AmountSat, ChangeSat: p.ChangeSat, FeeSat: p.FeeSat}
	if p.Input.Outpoint != f.UTXO.Outpoint || p.Input.AmountSat != f.UTXO.AmountSat || !bytes.Equal(p.Input.Script, f.UTXO.Script) || len(signature) != 64 {
		return r, ErrRegtest
	}
	if e := bitcoin.VerifyPayment(p, p.Tx); e != nil {
		return r, e
	}
	var e error
	r.HeightBefore, e = Height(ctx, c)
	if e != nil {
		return r, e
	}
	r.Before, e = QueryUTXO(ctx, c, p.Input.Outpoint)
	if e != nil {
		return r, e
	}
	if CheckUTXO(r.Before, p.Input.AmountSat, p.Input.Script, 1) != nil {
		return r, ErrRegtest
	}
	h, e := bitcoin.PaymentHash(p)
	if e != nil {
		return r, e
	}
	r.Digest = hex.EncodeToString(h[:])
	p.Tx.TxIn[0].Witness = wire.TxWitness{bytes.Clone(signature)}
	bad := p.Tx.Copy()
	bad.TxIn[0].Witness[0][0] ^= 1
	rawBad, e := serialize(bad)
	if e != nil {
		return r, e
	}
	allowed, e := MempoolAccept(ctx, c, rawBad)
	if e != nil {
		return r, e
	}
	if allowed {
		return r, ErrRegtest
	}
	r.BadWitnessRejected = true
	r.RawTx, e = serialize(p.Tx)
	if e != nil {
		return r, e
	}
	allowed, e = MempoolAccept(ctx, c, r.RawTx)
	if e != nil {
		return r, e
	}
	if !allowed {
		return r, ErrRegtest
	}
	r.GoodWitnessAccepted = true
	r.TxID, r.BroadcastRecovered, e = BroadcastExact(ctx, c, p.Tx)
	if e != nil {
		return r, e
	}
	duplicate := func() error {
		var id string
		e := c.Call(ctx, "sendrawtransaction", []string{r.RawTx}, &id)
		if e != nil && !errors.Is(e, ErrCoreRPC) {
			return e
		}
		if e == nil && id != r.TxID {
			return ErrRegtest
		}
		return nil
	}
	if e = duplicate(); e != nil {
		return r, e
	}
	var pool []string
	if e = c.Call(ctx, "getrawmempool", nil, &pool); e != nil {
		return r, e
	}
	if len(pool) != 1 || pool[0] != r.TxID {
		return r, ErrRegtest
	}
	if e = Mine(ctx, c, miner, 1); e != nil {
		return r, e
	}
	r.HeightAfter, e = Height(ctx, c)
	if e != nil {
		return r, e
	}
	if r.HeightAfter != r.HeightBefore+1 {
		return r, ErrRegtest
	}
	stored, e := FetchTx(ctx, c, r.TxID)
	if e != nil {
		return r, e
	}
	storedRaw, e := serialize(stored)
	if e != nil || storedRaw != r.RawTx || bitcoin.VerifyPayment(p, stored) != nil {
		return r, ErrRegtest
	}
	var info struct {
		Confirmations int64
		BlockHash     string `json:"blockhash"`
	}
	if e = c.Call(ctx, "getrawtransaction", []string{r.TxID, "true"}, &info); e != nil {
		return r, e
	}
	if info.Confirmations < 1 || info.BlockHash == "" {
		return r, ErrRegtest
	}
	r.Confirmations = info.Confirmations
	r.BlockHash = info.BlockHash
	spent, e := QueryUTXO(ctx, c, p.Input.Outpoint)
	if e != nil {
		return r, e
	}
	if string(spent) != "null" {
		return r, ErrRegtest
	}
	r.InputSpent = true
	id, e := chainhash.NewHashFromStr(r.TxID)
	if e != nil {
		return r, e
	}
	r.RecipientAfter, e = QueryUTXO(ctx, c, wire.OutPoint{Hash: *id, Index: 0})
	if e != nil {
		return r, e
	}
	r.ChangeAfter, e = QueryUTXO(ctx, c, wire.OutPoint{Hash: *id, Index: 1})
	if e != nil {
		return r, e
	}
	if CheckUTXO(r.RecipientAfter, p.AmountSat, p.Tx.TxOut[0].PkScript, 1) != nil || CheckUTXO(r.ChangeAfter, p.ChangeSat, p.Tx.TxOut[1].PkScript, 1) != nil || p.Input.AmountSat != p.AmountSat+p.ChangeSat+p.FeeSat {
		return r, ErrRegtest
	}
	if e = duplicate(); e != nil {
		return r, e
	}
	if e = c.Call(ctx, "getrawmempool", nil, &pool); e != nil {
		return r, e
	}
	if len(pool) != 0 {
		return r, ErrRegtest
	}
	for i, want := range []json.RawMessage{r.RecipientAfter, r.ChangeAfter} {
		again, e := QueryUTXO(ctx, c, wire.OutPoint{Hash: *id, Index: uint32(i)})
		if e != nil {
			return r, e
		}
		if !bytes.Equal(again, want) {
			return r, ErrRegtest
		}
	}
	r.DuplicateSafe = true
	return r, nil
}
