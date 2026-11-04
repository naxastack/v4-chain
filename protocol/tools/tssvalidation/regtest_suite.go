package tssvalidation

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

type RegtestReport struct {
	Mode        string        `json:"mode"`
	Network     string        `json:"network"`
	RunID       string        `json:"run_id"`
	StateDir    string        `json:"state_dir"`
	CoreVersion int           `json:"core_version"`
	CorePID     int           `json:"core_pid"`
	CoreStopped bool          `json:"core_stopped"`
	Cases       []RegtestCase `json:"cases"`
	Limitations []string      `json:"limitations"`
}
type RegtestCase struct {
	Case            string           `json:"case"`
	PreviousMembers []party.ID       `json:"previous_members"`
	PreviousEpoch   uint64           `json:"previous_epoch"`
	Paths           [][]uint32       `json:"paths"`
	Members         []party.ID       `json:"members"`
	Epoch           uint64           `json:"epoch"`
	Root            string           `json:"public_root"`
	ChainCode       string           `json:"public_chain_code"`
	Addresses       []string         `json:"addresses"`
	Payments        []PaymentReceipt `json:"payments"`
}
type PaymentReceipt struct {
	Kind               string          `json:"kind"`
	Path               []uint32        `json:"path"`
	Address            string          `json:"funding_address"`
	InputTxID          string          `json:"input_txid"`
	InputIndex         uint32          `json:"input_index"`
	InputSat           int64           `json:"input_sat"`
	InputScript        string          `json:"input_script"`
	Before             json.RawMessage `json:"prevout_before"`
	Digest             string          `json:"sighash"`
	Signers            []party.ID      `json:"signers"`
	TxID               string          `json:"txid"`
	RawTx              string          `json:"raw_transaction"`
	RecipientSat       int64           `json:"recipient_sat"`
	ChangeSat          int64           `json:"change_sat"`
	FeeSat             int64           `json:"fee_sat"`
	InputSpent         bool            `json:"input_spent"`
	BadWitnessRejected bool            `json:"bad_witness_rejected"`
	DuplicateSafe      bool            `json:"duplicate_safe"`
	Confirmations      int64           `json:"confirmations"`
	BlockHash          string          `json:"block_hash"`
	RecipientAfter     json.RawMessage `json:"recipient_after"`
	ChangeAfter        json.RawMessage `json:"change_after"`
}

func mathError(e error) error {
	if e == nil {
		return nil
	}
	if isCancellation(e) || e == ErrResourceBudget {
		return e
	}
	return ErrRegtestMath
}
func publicAddresses(f *Fixture) ([]string, error) {
	var addresses []string
	for _, path := range demoPaths() {
		p, e := DerivePath(f.Root(), path)
		if e != nil {
			return nil, e
		}
		out, e := BuildOutput(p)
		if e != nil {
			return nil, e
		}
		addresses = append(addresses, out.Address)
	}
	return addresses, nil
}
func chainScript(address string) ([]byte, error) {
	a, e := btcutil.DecodeAddress(address, &chaincfg.RegressionNetParams)
	if e != nil || !a.IsForNet(&chaincfg.RegressionNetParams) {
		return nil, ErrRegtest
	}
	return txscript.PayToAddrScript(a)
}
func mine(ctx context.Context, c CLIClient, address string, n int) error {
	var hashes []string
	if e := c.Call(ctx, "generatetoaddress", []string{strconv.Itoa(n), address}, &hashes); e != nil {
		return e
	}
	if len(hashes) != n {
		return ErrRegtest
	}
	return nil
}
func utxoQuery(ctx context.Context, c CLIClient, out wire.OutPoint) (json.RawMessage, error) {
	var raw json.RawMessage
	e := c.Call(ctx, "gettxout", []string{out.Hash.String(), strconv.FormatUint(uint64(out.Index), 10), "true"}, &raw)
	return raw, e
}
func checkUTXO(raw json.RawMessage, amount int64, script []byte) error {
	var v struct {
		Value         json.RawMessage `json:"value"`
		Confirmations int64           `json:"confirmations"`
		Script        struct {
			Hex string `json:"hex"`
		} `json:"scriptPubKey"`
	}
	if string(raw) == "null" || json.Unmarshal(raw, &v) != nil || v.Confirmations < 1 {
		return ErrRegtest
	}
	sat, e := parseSatoshi(v.Value)
	if e != nil || sat != amount || v.Script.Hex != hex.EncodeToString(script) {
		return ErrRegtest
	}
	return nil
}
func fetchTx(ctx context.Context, c CLIClient, id string) (*wire.MsgTx, error) {
	var text string
	if e := c.Call(ctx, "getrawtransaction", []string{id, "false"}, &text); e != nil {
		return nil, e
	}
	raw, e := hex.DecodeString(text)
	if e != nil {
		return nil, ErrRegtest
	}
	tx := wire.NewMsgTx(2)
	r := bytes.NewReader(raw)
	if tx.Deserialize(r) != nil || r.Len() != 0 || tx.TxHash().String() != id {
		return nil, ErrRegtest
	}
	return tx, nil
}
func fund(ctx context.Context, c CLIClient, miner, address string) (FundingUTXO, error) {
	var empty FundingUTXO
	var id string
	if e := c.Call(ctx, "sendtoaddress", []string{address, "0.00100000"}, &id); e != nil {
		return empty, e
	}
	if e := mine(ctx, c, miner, 1); e != nil {
		return empty, e
	}
	tx, e := fetchTx(ctx, c, id)
	if e != nil {
		return empty, e
	}
	script, e := chainScript(address)
	if e != nil {
		return empty, e
	}
	found := -1
	for i, out := range tx.TxOut {
		if out.Value == 100000 && bytes.Equal(script, out.PkScript) {
			if found >= 0 {
				return empty, ErrRegtest
			}
			found = i
		}
	}
	if found < 0 {
		return empty, ErrRegtest
	}
	u := FundingUTXO{Outpoint: wire.OutPoint{Hash: tx.TxHash(), Index: uint32(found)}, AmountSat: 100000, Script: script}
	raw, e := utxoQuery(ctx, c, u.Outpoint)
	if e != nil {
		return empty, e
	}
	if e = checkUTXO(raw, u.AmountSat, u.Script); e != nil {
		return empty, e
	}
	return u, nil
}
func serializeTx(tx *wire.MsgTx) (string, error) {
	var b bytes.Buffer
	if e := tx.Serialize(&b); e != nil {
		return "", ErrRegtest
	}
	return hex.EncodeToString(b.Bytes()), nil
}
func mempoolAccept(ctx context.Context, c CLIClient, raw string) (bool, error) {
	encoded, _ := json.Marshal([]string{raw})
	var results []struct {
		Allowed bool   `json:"allowed"`
		TxID    string `json:"txid"`
	}
	if e := c.Call(ctx, "testmempoolaccept", []string{string(encoded)}, &results); e != nil {
		return false, e
	}
	if len(results) != 1 {
		return false, ErrRegtest
	}
	return results[0].Allowed, nil
}
func pay(ctx context.Context, c CLIClient, miner, address, kind string, path []uint32, u FundingUTXO, next *Fixture, selected []party.ID) (PaymentReceipt, error) {
	r := PaymentReceipt{Kind: kind, Path: append([]uint32(nil), path...), Address: address, InputTxID: u.Outpoint.Hash.String(), InputIndex: u.Outpoint.Index, InputSat: u.AmountSat, InputScript: hex.EncodeToString(u.Script), Signers: selected, RecipientSat: 50000, ChangeSat: 48000, FeeSat: 2000}
	var e error
	r.Before, e = utxoQuery(ctx, c, u.Outpoint)
	if e != nil {
		return r, e
	}
	if e = checkUTXO(r.Before, u.AmountSat, u.Script); e != nil {
		return r, e
	}
	var recipient string
	if e = c.Call(ctx, "getnewaddress", []string{"", "bech32m"}, &recipient); e != nil {
		return r, e
	}
	recipientScript, e := chainScript(recipient)
	if e != nil {
		return r, e
	}
	p, e := BuildPayment(u, recipientScript, u.Script, 50000, 2000)
	if e != nil {
		return r, ErrRegtest
	}
	digest, e := PaymentHash(p)
	if e != nil {
		return r, ErrRegtest
	}
	r.Digest = hex.EncodeToString(digest[:])
	derived, e := DerivePath(next.Root(), path)
	if e != nil {
		return r, mathError(e)
	}
	out, e := BuildOutput(derived)
	if e != nil {
		return r, mathError(e)
	}
	if !bytes.Equal(out.Script, u.Script) {
		return r, ErrRegtestMath
	}
	signers, e := PrepareSigners(next, derived, out)
	if e != nil {
		return r, mathError(e)
	}
	sig, e := RunThresholdSign(ctx, signers, selected, digest)
	if e != nil {
		return r, mathError(e)
	}
	p.Tx.TxIn[0].Witness = wire.TxWitness{sig[:]}
	if e = VerifyPayment(p, p.Tx); e != nil {
		return r, ErrRegtest
	}
	bad := p.Tx.Copy()
	bad.TxIn[0].Witness[0][0] ^= 1
	rawBad, e := serializeTx(bad)
	if e != nil {
		return r, e
	}
	allowed, e := mempoolAccept(ctx, c, rawBad)
	if e != nil {
		return r, e
	}
	if allowed {
		return r, ErrRegtest
	}
	r.BadWitnessRejected = true
	r.RawTx, e = serializeTx(p.Tx)
	if e != nil {
		return r, e
	}
	allowed, e = mempoolAccept(ctx, c, r.RawTx)
	if e != nil {
		return r, e
	}
	if !allowed {
		return r, ErrRegtest
	}
	expected := p.Tx.TxHash().String()
	if e = c.Call(ctx, "sendrawtransaction", []string{r.RawTx}, &r.TxID); e != nil {
		return r, e
	}
	if r.TxID != expected {
		return r, ErrRegtest
	}
	// A duplicate may return the same txid or an already-known error. Query state
	// independently; never infer idempotence solely from an error message.
	var duplicate string
	dupErr := c.Call(ctx, "sendrawtransaction", []string{r.RawTx}, &duplicate)
	if dupErr != nil && dupErr != ErrCoreRPC {
		return r, dupErr
	}
	if dupErr == nil && duplicate != r.TxID {
		return r, ErrRegtest
	}
	var pool []string
	if e = c.Call(ctx, "getrawmempool", nil, &pool); e != nil {
		return r, e
	}
	if len(pool) != 1 || pool[0] != r.TxID {
		return r, ErrRegtest
	}
	if e = mine(ctx, c, miner, 1); e != nil {
		return r, e
	}
	stored, e := fetchTx(ctx, c, r.TxID)
	if e != nil {
		return r, e
	}
	storedHex, e := serializeTx(stored)
	if e != nil || storedHex != r.RawTx || VerifyPayment(p, stored) != nil {
		return r, ErrRegtest
	}
	var info struct {
		Confirmations int64  `json:"confirmations"`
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
	spent, e := utxoQuery(ctx, c, u.Outpoint)
	if e != nil {
		return r, e
	}
	if string(spent) != "null" {
		return r, ErrRegtest
	}
	r.InputSpent = true
	h, e := chainhash.NewHashFromStr(r.TxID)
	if e != nil {
		return r, ErrRegtest
	}
	r.RecipientAfter, e = utxoQuery(ctx, c, wire.OutPoint{Hash: *h, Index: 0})
	if e != nil {
		return r, e
	}
	r.ChangeAfter, e = utxoQuery(ctx, c, wire.OutPoint{Hash: *h, Index: 1})
	if e != nil {
		return r, e
	}
	if checkUTXO(r.RecipientAfter, 50000, recipientScript) != nil || checkUTXO(r.ChangeAfter, 48000, u.Script) != nil {
		return r, ErrRegtest
	}
	dupErr = c.Call(ctx, "sendrawtransaction", []string{r.RawTx}, &duplicate)
	if dupErr != nil && dupErr != ErrCoreRPC {
		return r, dupErr
	}
	if dupErr == nil && duplicate != r.TxID {
		return r, ErrRegtest
	}
	if e = c.Call(ctx, "getrawmempool", nil, &pool); e != nil {
		return r, e
	}
	if len(pool) != 0 {
		return r, ErrRegtest
	}
	// Repeat exact output queries after confirmed replay; amounts cannot double.
	again, e := utxoQuery(ctx, c, wire.OutPoint{Hash: *h, Index: 0})
	if e != nil {
		return r, e
	}
	if !bytes.Equal(again, r.RecipientAfter) {
		return r, ErrRegtest
	}
	again, e = utxoQuery(ctx, c, wire.OutPoint{Hash: *h, Index: 1})
	if e != nil {
		return r, e
	}
	if !bytes.Equal(again, r.ChangeAfter) {
		return r, ErrRegtest
	}
	r.DuplicateSafe = true
	return r, nil
}

func RunRegtest(ctx context.Context, o RegtestOptions) (report RegtestReport, err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	report = RegtestReport{Mode: "regtest", Network: "regtest", StateDir: o.StateDir, Limitations: []string{"Trusted in-process fixture, not real DKG or production custody.", "Old sufficient shares remain capable; side-channel risk remains deferred.", "No NAXA integration, persistent shares, public testnet or production assets."}}
	core, e := startCore(ctx, o)
	if e != nil {
		return report, e
	}
	report.RunID = core.runID
	report.CorePID = core.cmd.Process.Pid
	defer func() {
		if e := core.Close(); e != nil {
			err = e
		}
		report.CoreStopped = core.closeErr == nil
	}()
	c := core.client
	var network struct {
		Version int `json:"version"`
	}
	if e = c.Call(ctx, "getnetworkinfo", nil, &network); e != nil {
		return report, e
	}
	report.CoreVersion = network.Version
	var result json.RawMessage
	if e = c.Call(ctx, "createwallet", []string{"funding"}, &result); e != nil {
		return report, e
	}
	c.Wallet = "funding"
	var miner string
	if e = c.Call(ctx, "getnewaddress", []string{"", "bech32m"}, &miner); e != nil {
		return report, e
	}
	if e = mine(ctx, c, miner, 101); e != nil {
		return report, e
	}
	var grown *Fixture
	for _, name := range []string{"two-refreshes", "replace-overlap", "replace-all", "add-member", "remove-member"} {
		var current *Fixture
		if name == "remove-member" {
			current = grown
			if current == nil {
				return report, ErrRegtestMath
			}
		} else {
			current, e = RunFixture([]party.ID{"A", "B", "C"}, 2)
			if e != nil {
				return report, mathError(e)
			}
		}
		previousMembers, previousEpoch := current.IDs(), current.epoch
		root := current.Root()
		addresses, e := publicAddresses(current)
		if e != nil {
			return report, mathError(e)
		}
		old := make([]FundingUTXO, len(addresses))
		for i, address := range addresses {
			old[i], e = fund(ctx, c, miner, address)
			if e != nil {
				return report, fmt.Errorf("%w: old funding %d", e, i)
			}
		}
		switch name {
		case "two-refreshes":
			for i := 0; i < 2; i++ {
				current, e = RefreshFixture(ctx, current)
				if e != nil {
					return report, mathError(e)
				}
			}
		case "replace-overlap":
			current, e = ReshareSameThreshold(ctx, current, []party.ID{"A", "B", "D"})
		case "replace-all":
			current, e = ReshareSameThreshold(ctx, current, []party.ID{"D", "E", "F"})
		case "add-member":
			current, e = ReshareSameThreshold(ctx, current, []party.ID{"A", "B", "C", "D"})
			if e == nil {
				grown = current
			}
		case "remove-member":
			current, e = ReshareSameThreshold(ctx, current, []party.ID{"A", "B", "C"})
		}
		if e != nil {
			return report, mathError(e)
		}
		after, e := publicAddresses(current)
		if e != nil || current.Root() != root || len(after) != 10 {
			return report, ErrRegtest
		}
		for i := range addresses {
			if addresses[i] != after[i] {
				return report, ErrRegtest
			}
		}
		fresh := make([]FundingUTXO, len(addresses))
		for i, address := range addresses {
			fresh[i], e = fund(ctx, c, miner, address)
			if e != nil {
				return report, fmt.Errorf("%w: new funding %d", e, i)
			}
		}
		rec := RegtestCase{Case: name, PreviousMembers: previousMembers, PreviousEpoch: previousEpoch, Paths: demoPaths(), Members: current.IDs(), Epoch: current.epoch, Root: hex.EncodeToString(root.Point[:]), ChainCode: hex.EncodeToString(root.ChainCode[:]), Addresses: addresses}
		for index, path := range demoPaths() {
			pairs := [][]party.ID{{"A", "B"}, {"A", "C"}, {"B", "C"}}
			switch name {
			case "replace-overlap":
				pairs = [][]party.ID{{"A", "D"}, {"B", "D"}}
			case "replace-all":
				pairs = [][]party.ID{{"D", "E"}, {"D", "F"}, {"E", "F"}}
			case "add-member":
				pairs = [][]party.ID{{"A", "D"}, {"B", "D"}, {"C", "D"}}
			}
			selected := pairs[index%len(pairs)]
			for i, u := range []FundingUTXO{old[index], fresh[index]} {
				receipt, e := pay(ctx, c, miner, addresses[index], []string{"old-utxo", "new-utxo"}[i], path, u, current, selected)
				if e != nil {
					return report, fmt.Errorf("%w: %s address %d payment %d", e, name, index, i)
				}
				rec.Payments = append(rec.Payments, receipt)
			}
		}
		report.Cases = append(report.Cases, rec)
	}
	return report, ctx.Err()
}
