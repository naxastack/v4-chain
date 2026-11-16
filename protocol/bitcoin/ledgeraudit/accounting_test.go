package ledgeraudit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil/bech32"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

func accountingFixture(t *testing.T, state string) image {
	t.Helper()
	store, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	cfg := headers.Config{Network: "regtest", MaxBatch: 128, MaxRecords: 1000, MaxRollback: 128}
	chain, e := headers.Open(cfg, store, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	genesis := *chaincfg.RegressionNetParams.GenesisHash
	owner := bytes.Repeat([]byte{1}, 20)
	owner5, _ := bech32.ConvertBits(owner, 8, 5, true)
	ownerAddress, _ := bech32.Encode("dydx", owner5)
	deposit := wire.NewMsgTx(2)
	deposit.AddTxIn(&wire.TxIn{})
	deposit.AddTxOut(wire.NewTxOut(10000, []byte{0x51}))
	parent := chaincfg.RegressionNetParams.GenesisBlock.Header
	mine := func(tx *wire.MsgTx) wire.BlockHeader {
		h := wire.BlockHeader{Version: 1, PrevBlock: parent.BlockHash(), MerkleRoot: tx.TxHash(), Timestamp: parent.Timestamp.Add(time.Second), Bits: parent.Bits}
		for {
			hash := h.BlockHash()
			if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
				break
			}
			h.Nonce++
		}
		var b bytes.Buffer
		_ = h.Serialize(&b)
		if _, e := chain.Submit([][]byte{b.Bytes()}, time.Now()); e != nil {
			t.Fatal(e)
		}
		parent = h
		return h
	}
	first := mine(deposit)
	mine(deposit)
	im := image{header: Header{Version: 1, ChainID: "audit-test", Height: 9, AppHash: strings.Repeat("ab", 32), Network: "regtest", Genesis: genesis.String(), Depth: 2, Denom: "naxabtc", Escrow: "escrow", Pool: "pool", Assets: map[uint32]string{0: "uusdc", 2: "naxabtc"}}, rows: map[string]record{}}
	put := func(kind string, key []byte, v any) {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		im.rows[kind+"/"+string(key)] = record{Kind: kind, Key: key, Value: b}
	}
	putBridge := func(key []byte, v any) { put("bridge", key, v) }
	ref := evidence.Ref{Genesis: genesis, BlockHash: first.BlockHash(), TxID: deposit.TxHash()}
	op := classification.Outpoint{Genesis: genesis, TxID: deposit.TxHash()}
	source := issuance.Source{Outpoint: op, AmountSat: 10000, Active: true, Credited: state != "unissued", ObservedAt: 1}
	proof := func(tx *wire.MsgTx, block wire.BlockHeader, height uint32) classification.PositionRef {
		var raw bytes.Buffer
		_ = tx.Serialize(&raw)
		r := evidence.Ref{Genesis: genesis, BlockHash: block.BlockHash(), TxID: tx.TxHash()}
		key := append([]byte("btc/evidence/v1/item/"), r.Genesis[:]...)
		key = append(key, r.BlockHash[:]...)
		key = append(key, []byte{0, 0, 0, 0}...)
		key = append(key, r.TxID[:]...)
		putBridge(key, struct {
			Format  uint32
			Request evidence.Request
			Height  uint32
		}{1, evidence.Request{Genesis: genesis, BlockHash: r.BlockHash, RuleVersion: 1, RawTx: raw.Bytes()}, height})
		return classification.PositionRef{Evidence: r, Height: height}
	}
	putBridge(opKey(classification.Prefix+"output/", op), classification.OutputFact{Outpoint: op, AmountSat: 10000, Script: []byte{0x51}, Positions: []classification.PositionRef{proof(deposit, first, 1)}})
	summary := issuance.ReserveSummary{ReserveSat: 10000, SupplySat: 10000, Credits: 1}
	if state == "unissued" {
		summary.SupplySat = 0
		summary.UnissuedSat = 10000
		summary.Credits = 0
	} else {
		putBridge(opKey(issuance.Prefix+"credit/", op), issuance.CreditRecord{Plan: issuance.Plan{Outpoint: op, Recipient: ownerAddress, AmountSat: 10000, Ref: ref, RuleVersion: 1}, Height: 1, JournalID: 1, State: "committed", MintConsumed: true})
		var id [8]byte
		binary.BigEndian.PutUint64(id[:], 1)
		putBridge(append([]byte(issuance.Prefix+"journal/"), id[:]...), issuance.Journal{ID: 1, Operation: "credit", Outpoint: op, AmountSat: 10000, Height: 1})
	}
	if state == "locked" || state == "settled" || state == "displaced" {
		id := [32]byte{1}
		pid := [32]byte{2}
		permitID := [32]byte{3}
		req := redemption.Request{ID: id, ChainID: "audit-test", Genesis: genesis, Owner: "alice", Script: []byte{0x52}, GrossSat: 3000, CreatedHeight: 2, State: redemption.Locked}
		if state != "locked" {
			req.State = redemption.Signed
			tx := wire.NewMsgTx(2)
			tx.AddTxIn(wire.NewTxIn(wire.NewOutPoint(&op.TxID, op.Vout), nil, nil))
			tx.AddTxOut(wire.NewTxOut(2500, []byte{0x52}))
			tx.AddTxOut(wire.NewTxOut(7000, []byte{0x51}))
			var raw bytes.Buffer
			_ = tx.Serialize(&raw)
			plan := redemption.Plan{ID: pid, RequestID: id, Inputs: []redemption.UTXO{{Outpoint: op, AmountSat: 10000, Script: []byte{0x51}}}, UnsignedTx: raw.Bytes(), ReceiveSat: 2500, ChangeSat: 7000, FeeSat: 500, Revision: 1}
			putBridge([]byte(fmt.Sprintf("%splan/%x/0000000000000001", redemption.Prefix, id)), plan)
			permit := redemption.SignPermit{ID: permitID, RequestID: id, PlanID: pid}
			putBridge([]byte(fmt.Sprintf("%spermit/%x", redemption.Prefix, id)), permit)
			putBridge([]byte(fmt.Sprintf("%ssigned/%x", redemption.Prefix, id)), redemption.SignedWithdrawal{PermitID: permitID, PlanID: pid, SignedTx: raw.Bytes(), TxID: [32]byte(tx.TxHash())})
			block := mine(tx)
			mine(tx)
			change := classification.Outpoint{Genesis: genesis, TxID: tx.TxHash(), Vout: 1}
			putBridge([]byte(fmt.Sprintf("%ssettlement/%x", redemption.Prefix, permitID)), redemption.Settlement{PermitID: permitID, PlanID: pid, TxID: [32]byte(tx.TxHash()), SettledHeight: 5, ChangeOutpoint: change, Displaced: state == "displaced"})
			putBridge(opKey(classification.Prefix+"output/", change), classification.OutputFact{Outpoint: change, AmountSat: 7000, Script: []byte{0x51}, Positions: []classification.PositionRef{proof(tx, block, 3)}})
			putBridge(opKey(issuance.Prefix+"source/", change), issuance.Source{Outpoint: change, AmountSat: 7000, Active: state != "displaced", Reason: "change"})
			source.Active = false
			summary.ReserveSat = 7000
			summary.SupplySat = 7000
			if state == "displaced" {
				summary.ReserveSat = 0
				summary.DeficitSat = 7000
				summary.Paused = true
				summary.Reason = "settlement_displaced"
			}
		}
		putBridge([]byte(fmt.Sprintf("%srequest/%x", redemption.Prefix, id)), req)
	}
	putBridge(opKey(issuance.Prefix+"source/", op), source)
	putBridge([]byte(issuance.Prefix+"summary"), summary)
	put("supply", []byte("naxabtc"), fmt.Sprint(summary.SupplySat))
	put("supply", []byte("uusdc"), "1000")
	alice := summary.SupplySat
	if state == "locked" {
		alice -= 3000
		put("bank", []byte("escrow/naxabtc"), Balance{"escrow", "naxabtc", "3000"})
	}
	put("bank", []byte("alice/naxabtc"), Balance{"alice", "naxabtc", fmt.Sprint(alice)})
	put("bank", []byte("pool/uusdc"), Balance{"pool", "uusdc", "1000"})
	put("position", []byte("alice/2/0"), Position{Owner: "alice", Number: 2, Pool: "pool", Amount: "1000", Reserved: "500"})
	putBridge([]byte{1}, struct {
		RuleVersion uint32
		Headers     headers.Config
	}{1, cfg})
	controlKey := []byte("btc/registry/v2/controlled-script/51")
	im.rows["bridge/"+string(controlKey)] = record{Kind: "bridge", Key: controlKey, Value: []byte{1}}
	registeredKey := []byte("btc/registry/v2/registered-script/51")
	im.rows["bridge/"+string(registeredKey)] = record{Kind: "bridge", Key: registeredKey, Value: owner}
	putBridge([]byte("btc/registry/v2/metadata"), map[string]any{"Policy": map[string]any{"ChainID": "audit-test", "Network": "regtest", "Genesis": genesis[:]}})
	if e = store.View(func(r kv.Reader) error {
		return r.ForEach(nil, func(k, v []byte) error {
			im.rows["bridge/"+string(k)] = record{Kind: "bridge", Key: k, Value: v}
			return nil
		})
	}); e != nil {
		t.Fatal(e)
	}
	im.header.TipHash = chain.Tip().Hash.String()
	im.header.TipHeight = uint32(chain.Tip().Height)
	return im
}

func encodeImage(t *testing.T, im image) []byte {
	t.Helper()
	var b bytes.Buffer
	w, e := NewWriter(&b, im.header)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range im.rows {
		var v any = r.Value
		if r.Kind == "bridge" {
			v = []byte(r.Value)
		}
		if e = w.Add(r.Kind, r.Key, v); e != nil {
			t.Fatal(e)
		}
	}
	if e = w.Finish(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestIndependentAccountingStates(t *testing.T) {
	for _, state := range []string{"unissued", "credited", "locked", "settled", "displaced"} {
		t.Run(state, func(t *testing.T) {
			im := accountingFixture(t, state)
			r, e := ReadAndAudit(bytes.NewReader(encodeImage(t, im)))
			if e != nil {
				t.Fatal(e)
			}
			if state == "locked" && (r.ReserveSat != 10000 || r.LockedSat != 3000) {
				t.Fatal(r)
			}
			if state == "displaced" && (r.BurnedSat != 3000 || r.SupplySat != 7000 || r.DeficitSat != 7000) {
				t.Fatal(r)
			}
		})
	}
}
func TestIndependentAuditRejectsRechecksummedMissingRows(t *testing.T) {
	for _, prefix := range []string{"bridge/" + issuance.Prefix + "credit/", "bridge/" + redemption.Prefix + "settlement/", "position/", "bridge/btc/evidence/v1/item/", "bridge/btc/registry/v2/controlled-script/", "bridge/btc/registry/v2/registered-script/", "bridge/btc/registry/v2/metadata"} {
		t.Run(prefix, func(t *testing.T) {
			im := accountingFixture(t, "settled")
			for k := range im.rows {
				if strings.HasPrefix(k, prefix) {
					delete(im.rows, k)
					break
				}
			}
			if _, e := ReadAndAudit(bytes.NewReader(encodeImage(t, im))); e == nil {
				t.Fatal("accepted missing semantic record")
			}
		})
	}
}

func TestMissingSummaryOnlyAllowedBeforeAnyActivity(t *testing.T) {
	im, e := read(bytes.NewReader(fixture(t, nil)))
	if e != nil {
		t.Fatal(e)
	}
	delete(im.rows, "bridge/"+issuance.Prefix+"summary")
	if _, e = ReadAndAudit(bytes.NewReader(encodeImage(t, im))); e != nil {
		t.Fatal(e)
	}
	im = accountingFixture(t, "unissued")
	delete(im.rows, "bridge/"+issuance.Prefix+"summary")
	if _, e = ReadAndAudit(bytes.NewReader(encodeImage(t, im))); e == nil {
		t.Fatal("missing nonempty ledger summary accepted")
	}
}

func TestAuditUsesPersistedHeaderValidationTime(t *testing.T) {
	im := accountingFixture(t, "credited")
	key := "bridge/btc/headers/v1/meta"
	row := im.rows[key]
	var meta map[string]json.RawMessage
	if e := json.Unmarshal(row.Value, &meta); e != nil {
		t.Fatal(e)
	}
	var tip map[string]json.RawMessage
	if e := json.Unmarshal(meta["Tip"], &tip); e != nil {
		t.Fatal(e)
	}
	tip["LastProgress"], _ = json.Marshal(time.Now().AddDate(10, 0, 0).Unix())
	meta["Tip"], _ = json.Marshal(tip)
	row.Value, _ = json.Marshal(meta)
	im.rows[key] = row
	if _, e := ReadAndAudit(bytes.NewReader(encodeImage(t, im))); e != nil {
		t.Fatal("audit depended on current wall clock", e)
	}
}
