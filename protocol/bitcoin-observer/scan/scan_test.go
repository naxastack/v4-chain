package scan

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
)

type memorySource struct {
	blocks   map[chainhash.Hash][]byte
	heights  map[int64]chainhash.Hash
	previous map[chainhash.Hash]Located
	err      error
}

func (s *memorySource) Hash(_ context.Context, h int64) (chainhash.Hash, error) {
	v, ok := s.heights[h]
	if !ok {
		return v, errors.New("missing height")
	}
	return v, s.err
}
func (s *memorySource) Block(_ context.Context, h chainhash.Hash) ([]byte, error) {
	v, ok := s.blocks[h]
	if !ok {
		return nil, errors.New("missing block")
	}
	return bytes.Clone(v), s.err
}
func (s *memorySource) Locate(_ context.Context, h chainhash.Hash) (Located, error) {
	v, ok := s.previous[h]
	if !ok {
		return v, errors.New("missing prevout")
	}
	return v, s.err
}
func script(n byte) []byte { return append([]byte{0, 20}, bytes.Repeat([]byte{n}, 20)...) }
func coinbase(n byte) *wire.MsgTx {
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: 0xffffffff}, []byte{1, n}, nil))
	tx.AddTxOut(wire.NewTxOut(50*1e8, script(3)))
	return tx
}
func block(parent chainhash.Hash, txs ...*wire.MsgTx) (chainhash.Hash, []byte) {
	b := wire.MsgBlock{Header: wire.BlockHeader{Version: 1, PrevBlock: parent, Timestamp: time.Unix(1700000000, 0), Bits: chaincfg.RegressionNetParams.PowLimitBits}, Transactions: txs}
	tree := blockchain.BuildMerkleTreeStore(btcutil.NewBlock(&b).Transactions(), false)
	b.Header.MerkleRoot = *tree[len(tree)-1]
	var raw bytes.Buffer
	_ = b.Serialize(&raw)
	return b.BlockHash(), raw.Bytes()
}
func fixture(t *testing.T) (*memorySource, *registry.Index, Config, chainhash.Hash) {
	t.Helper()
	g := *chaincfg.RegressionNetParams.GenesisHash
	index, e := registry.NewIndex("naxa-test", registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{script(1), script(2), script(3)})}, Anchor: registry.Point{Hash: g[:]}, Controls: [][]byte{script(1), script(2), script(3)}, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: script(1), Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}}}, Total: 1})
	if e != nil {
		t.Fatal(e)
	}
	return &memorySource{blocks: map[chainhash.Hash][]byte{}, heights: map[int64]chainhash.Hash{0: g}, previous: map[chainhash.Hash]Located{}}, index, DefaultConfig(), g
}
func TestWholeBlockAllOutputsAndPrevouts(t *testing.T) {
	s, index, c, g := fixture(t)
	fund := coinbase(1)
	ph, pr := block(g, fund)
	s.blocks[ph] = pr
	s.heights[1] = ph
	s.previous[fund.TxHash()] = Located{BlockHash: ph, Height: 1}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: fund.TxHash(), Index: 0}, nil, nil))
	for n := 0; n < 15; n++ {
		tx.AddTxOut(wire.NewTxOut(int64(n+1), script(byte(n%2+1))))
	}
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: tx.TxHash(), Index: 0}, nil, nil))
	spend.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
	h, raw := block(ph, coinbase(2), tx, spend)
	s.blocks[h] = raw
	s.heights[2] = h
	r, e := Read(context.Background(), s, index, c, 2, &ph)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Events) != 18 || len(r.Evidence) != 4 {
		t.Fatalf("events=%d evidence=%d", len(r.Events), len(r.Evidence))
	}
	registered, unregistered, inputs := 0, 0, 0
	for _, v := range r.Events {
		if v.Kind == Input {
			inputs++
			continue
		}
		if bytes.Equal(v.Script, script(1)) {
			if v.RegistrationID != 1 || v.Recipient != "alice" {
				t.Fatal(v)
			}
			registered++
		} else {
			if v.RegistrationID != 0 {
				t.Fatal(v)
			}
			unregistered++
		}
	}
	if registered != 8 || unregistered != 8 || inputs != 2 {
		t.Fatal(registered, unregistered, inputs)
	}
	if r.Evidence[1].TxID != fund.TxHash() {
		t.Fatal("missing earlier block proof")
	}
	t.Logf("complete block: outputs=16 controlled inputs=2 evidence=4 (including external prevout)")
}
func TestFailuresReturnNoPartialResult(t *testing.T) {
	for _, kind := range []string{"parent", "missing-prevout", "out-of-range", "negative", "sum-overflow", "trailing", "merkle", "budget", "tx-budget", "duplicate", "forward", "wrong-genesis", "stale-position"} {
		t.Run(kind, func(t *testing.T) {
			s, index, c, g := fixture(t)
			fund := coinbase(3)
			ph, pr := block(g, fund)
			s.blocks[ph] = pr
			s.heights[1] = ph
			s.previous[fund.TxHash()] = Located{BlockHash: ph, Height: 1}
			tx := wire.NewMsgTx(2)
			tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: fund.TxHash(), Index: 0}, nil, nil))
			tx.AddTxOut(wire.NewTxOut(10, script(1)))
			parent := ph
			txs := []*wire.MsgTx{coinbase(4), tx}
			switch kind {
			case "parent":
				parent[0] ^= 1
			case "missing-prevout":
				delete(s.previous, fund.TxHash())
			case "out-of-range":
				tx.TxIn[0].PreviousOutPoint.Index = 10
			case "negative":
				tx.TxOut[0].Value = -1
			case "sum-overflow":
				tx.TxOut[0].Value = 21000000 * 1e8
				tx.AddTxOut(wire.NewTxOut(1, script(2)))
			case "budget":
				c.MaxEvents = 1
			case "tx-budget":
				c.MaxTxBytes = 60
			case "duplicate":
				txs = append(txs, tx)
			case "forward":
				next := wire.NewMsgTx(2)
				next.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: tx.TxHash(), Index: 0}, nil, nil))
				next.AddTxOut(wire.NewTxOut(1, script(2)))
				txs = []*wire.MsgTx{coinbase(4), next, tx}
			case "wrong-genesis":
				s.heights[0] = chainhash.Hash{}
			case "stale-position":
				s.heights[1] = g
			}
			h, raw := block(parent, txs...)
			switch kind {
			case "trailing":
				raw = append(raw, 0)
			case "merkle":
				raw[36] ^= 1
				h = chainhash.DoubleHashH(raw[:80])
			}
			s.blocks[h] = raw
			s.heights[2] = h
			r, e := Read(context.Background(), s, index, c, 2, &ph)
			if e == nil || r != nil {
				t.Fatalf("must fail closed: %+v %v", r, e)
			}
		})
	}
}
func TestGenesisAndEmptyRelevantBlock(t *testing.T) {
	s, index, c, g := fixture(t)
	var raw bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	s.blocks[g] = raw.Bytes()
	r, e := Read(context.Background(), s, index, c, 0, nil)
	if e != nil || len(r.Events) != 0 || !r.Genesis {
		t.Fatal(r, e)
	}
	cb := coinbase(8)
	cb.TxOut[0].PkScript = []byte{0x51}
	h, b := block(g, cb)
	s.blocks[h] = b
	s.heights[1] = h
	r, e = Read(context.Background(), s, index, c, 1, &g)
	if e != nil || len(r.Events) != 0 {
		t.Fatal(r, e)
	}
}
