package ledgeraudit

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/btcsuite/btcd/btcutil/bech32"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
)

type rawStore struct{ image }

func (s rawStore) Get(k []byte) ([]byte, error) {
	v, ok := s.rows["bridge/"+string(k)]
	if !ok {
		return nil, nil
	}
	return bytes.Clone(v.Value), nil
}
func (s rawStore) ForEach(prefix []byte, visit func([]byte, []byte) error) error {
	var keys []string
	for _, v := range s.rows {
		if v.Kind == "bridge" && bytes.HasPrefix(v.Key, prefix) {
			keys = append(keys, string(v.Key))
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, _ := s.Get([]byte(k))
		if e := visit([]byte(k), v); e != nil {
			return e
		}
	}
	return nil
}
func (s rawStore) View(f func(kv.Reader) error) error { return f(s) }
func (s rawStore) Update(func(kv.Writer) error) error { return errors.New("audit store is read-only") }

// Reuse the established Bitcoin header and Merkle primitives; do not reuse the
// issuance or redemption accounting validators to compute audit totals.
func checkProvenance(im image, sources map[classification.Outpoint]issuance.Source, reconciling bool) error {
	if len(sources) == 0 {
		return nil
	}
	var meta struct{ Policy registry.AddressPolicy }
	row, ok := im.rows["bridge/btc/registry/v2/metadata"]
	if !ok || json.Unmarshal(row.Value, &meta) != nil || meta.Policy.ChainID != im.header.ChainID || meta.Policy.Network != im.header.Network || !bytes.Equal(meta.Policy.Genesis, chaincfg.RegressionNetParams.GenesisHash[:]) {
		return errors.New("controlled registry domain mismatch")
	}
	var p struct {
		RuleVersion uint32
		Headers     headers.Config
	}
	if e := bridge(im, []byte{1}, &p); e != nil {
		return e
	}
	var clock struct {
		Tip          struct{ LastProgress int64 }
		RecoveryTime int64
	}
	clockRow, ok := im.rows["bridge/btc/headers/v1/meta"]
	if !ok || json.Unmarshal(clockRow.Value, &clock) != nil {
		return errors.New("missing persisted header validation time")
	}
	stamp := max(clock.Tip.LastProgress, clock.RecoveryTime)
	if stamp <= 0 {
		return errors.New("invalid persisted header validation time")
	}
	// Match headers.Chain.Export: replay under the authenticated state clock,
	// never the machine clock at the time the audit happens to run.
	chain, e := headers.OpenExisting(p.Headers, rawStore{im}, time.Unix(stamp, 0))
	if e != nil {
		return e
	}
	tip := chain.Tip()
	if tip.Hash.String() != im.header.TipHash || tip.Height < 0 || uint32(tip.Height) != im.header.TipHeight {
		return errors.New("header tip mismatch")
	}
	for op, source := range sources {
		var fact classification.OutputFact
		if e := bridge(im, opKey(classification.Prefix+"output/", op), &fact); e != nil {
			return e
		}
		control, ok := im.rows["bridge/btc/registry/v2/controlled-script/"+hex.EncodeToString(fact.Script)]
		if !ok || !bytes.Equal(control.Value, []byte{1}) {
			return errors.New("source script is outside committed controlled set")
		}
		if source.Credited {
			var credit issuance.CreditRecord
			if e := bridge(im, opKey(issuance.Prefix+"credit/", op), &credit); e != nil {
				return e
			}
			_, data, e := bech32.Decode(credit.Plan.Recipient)
			if e != nil {
				return e
			}
			owner, e := bech32.ConvertBits(data, 5, 8, false)
			if e != nil {
				return e
			}
			registered, ok := im.rows["bridge/btc/registry/v2/registered-script/"+hex.EncodeToString(fact.Script)]
			if !ok || !bytes.Equal(registered.Value, owner) {
				return errors.New("credit recipient does not own registered script")
			}
		}
		current := false
		for _, position := range fact.Positions {
			ref := position.Evidence
			key := append([]byte("btc/evidence/v1/item/"), ref.Genesis[:]...)
			key = append(key, ref.BlockHash[:]...)
			var n [4]byte
			binary.BigEndian.PutUint32(n[:], ref.TxIndex)
			key = append(key, n[:]...)
			key = append(key, ref.TxID[:]...)
			var rec struct {
				Format  uint32
				Request evidence.Request
				Height  uint32
			}
			if e := bridge(im, key, &rec); e != nil {
				return e
			}
			var tx wire.MsgTx
			if rec.Format != 1 || rec.Height != position.Height || ref.TxID != op.TxID || ref.Genesis != op.Genesis || rec.Request.RuleVersion != 1 || len(rec.Request.RawTx) > evidence.MaxRawTxBytes || rec.Request.Genesis != op.Genesis || rec.Request.BlockHash != ref.BlockHash || rec.Request.TxIndex != ref.TxIndex || tx.Deserialize(bytes.NewReader(rec.Request.RawTx)) != nil || tx.SerializeSize() != len(rec.Request.RawTx) || tx.TxHash() != op.TxID || uint64(op.Vout) >= uint64(len(tx.TxOut)) {
				return errors.New("raw transaction provenance mismatch")
			}
			out := tx.TxOut[op.Vout]
			if out.Value != source.AmountSat || !bytes.Equal(out.PkScript, fact.Script) {
				return errors.New("raw output mismatch")
			}
			head, e := chain.Header(ref.BlockHash)
			if e != nil {
				return e
			}
			var header wire.BlockHeader
			if header.Deserialize(bytes.NewReader(head.Raw)) != nil || head.Height < 0 || uint32(head.Height) != rec.Height {
				return errors.New("provenance header mismatch")
			}
			if e = evidence.VerifyMerklePath(tx.TxHash(), rec.Request.Siblings, rec.Request.TxIndex, header.MerkleRoot); e != nil {
				return e
			}
			if head.Canonical && tip.Height >= head.Height && uint64(tip.Height-head.Height)+1 >= uint64(im.header.Depth) {
				current = true
			}
		}
		if source.Active && !reconciling && !current {
			return errors.New("active reserve without mature canonical provenance")
		}
	}
	return nil
}
