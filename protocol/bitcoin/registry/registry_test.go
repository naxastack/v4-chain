package registry

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"sync"
	"testing"
)

func fixture(t *testing.T) (*leveldb.Store, Config, Block) {
	t.Helper()
	s, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	g := chaincfg.RegressionNetParams.GenesisHash
	a := Entry{Recipient: "alice", Script: append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...), CustodyKeyID: "test-root", DerivationReference: "alice-path", GenerationReference: "test-proof-alice", KeyEpoch: 1, RuleVersion: 1}
	b := a
	b.Recipient = "bob"
	b.Script = append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	b.DerivationReference = "bob-path"
	b.GenerationReference = "test-proof-bob"
	c := Config{Enabled: true, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], ScanAnchor: Point{Hash: g[:]}, Generators: []string{"generator"}, MaxAddresses: 100, Entries: []Entry{a, b}, ControlScripts: [][]byte{a.Script, b.Script, append([]byte{0, 20}, bytes.Repeat([]byte{3}, 20)...)}}
	return s, c, Block{Height: 1, Hash: bytes.Repeat([]byte{9}, 32)}
}
func initRegistry(t *testing.T, s kv.Store, c Config) {
	t.Helper()
	if e := Init(s, c, nil); e != nil {
		t.Fatal(e)
	}
}
func head() *Point { return &Point{Height: 1, Hash: bytes.Repeat([]byte{4}, 32)} }
func TestRequestFinalizeAndRetryAfterHeadChanges(t *testing.T) {
	s, c, b := fixture(t)
	initRegistry(t, s, c)
	v, e := Get(s, "alice")
	if e != nil || v.Record != nil {
		t.Fatal(e)
	}
	r, e := Request(s, c.ChainID, "alice", b)
	if e != nil || !r.Created || r.Record.Registration != nil {
		t.Fatal(e)
	}
	same, e := Request(s, c.ChainID, "alice", b)
	if e != nil || same.Created || same.Record.RequestID != r.Record.RequestID {
		t.Fatal(e)
	}
	r, e = Finalize(s, c.ChainID, "generator", r.Record.RequestID, c.Entries[0], b, head(), 1, true)
	if e != nil || !r.Created || r.Version != 1 {
		t.Fatal(e)
	}
	checkpoint := r.Record.Registration.Checkpoint
	retry, e := Finalize(s, c.ChainID, "generator", r.Record.RequestID, c.Entries[0], b, &Point{Height: 2, Hash: bytes.Repeat([]byte{5}, 32)}, 2, false)
	if e != nil || retry.Created || retry.Version != 1 || !bytes.Equal(retry.Record.Registration.Checkpoint.Hash, checkpoint.Hash) {
		t.Fatal("retry changed binding", e)
	}
	lookup, e := Lookup(s, c.Entries[0].Script)
	if e != nil || lookup.Record.Entry.Recipient != "alice" {
		t.Fatal(e)
	}
	again, e := Request(s, c.ChainID, "alice", b)
	if e != nil || again.Record.Registration.ID != 1 || again.Created {
		t.Fatal(e)
	}
}
func TestDeniedFinalizesAreAtomic(t *testing.T) {
	for _, kind := range []string{"signer", "chain", "recipient", "script", "key", "derivation", "proof", "epoch", "rule", "head", "ready"} {
		t.Run(kind, func(t *testing.T) {
			s, c, b := fixture(t)
			initRegistry(t, s, c)
			r, e := Request(s, c.ChainID, "alice", b)
			if e != nil {
				t.Fatal(e)
			}
			before, _ := Export(s)
			entry := c.Entries[0]
			signer, chain := "generator", c.ChainID
			p := head()
			ready := true
			switch kind {
			case "signer":
				signer = "alice"
			case "chain":
				chain = "other"
			case "recipient":
				entry.Recipient = "bob"
			case "script":
				entry.Script = c.ControlScripts[2]
			case "key":
				entry.CustodyKeyID = "other"
			case "derivation":
				entry.DerivationReference = "other"
			case "proof":
				entry.GenerationReference = "other"
			case "epoch":
				entry.KeyEpoch++
			case "rule":
				entry.RuleVersion++
			case "head":
				p = nil
			case "ready":
				ready = false
			}
			if _, e = Finalize(s, chain, signer, r.Record.RequestID, entry, b, p, 1, ready); e == nil {
				t.Fatal("invalid finalize accepted")
			}
			after, _ := Export(s)
			if !bytes.Equal(before, after) {
				t.Fatal("failed finalize mutated state")
			}
		})
	}
}
func TestConcurrencyCapacityAndGenesis(t *testing.T) {
	s, c, b := fixture(t)
	c.MaxAddresses = 2
	initRegistry(t, s, c)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := Request(s, c.ChainID, "alice", b); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	a, _ := Get(s, "alice")
	if a.Record.RequestID != 1 {
		t.Fatal("duplicate reservation")
	}
	if _, e := Request(s, c.ChainID, "outsider", b); e == nil {
		t.Fatal("unapproved user")
	}
	if _, e := Request(s, c.ChainID, "bob", b); e != nil {
		t.Fatal(e)
	}
	r, e := Finalize(s, c.ChainID, "generator", 1, c.Entries[0], b, head(), 1, true)
	if e != nil || r.Version != 1 {
		t.Fatal(e)
	}
	if n, e := Reconcile(s, func(Point) (bool, error) { return false, nil }); e != nil || len(n) != 1 {
		t.Fatal(e)
	}
	if n, e := Reconcile(s, func(Point) (bool, error) { return true, nil }); e != nil || len(n) != 0 {
		t.Fatal(e)
	}
	data, e := Export(s)
	if e != nil {
		t.Fatal(e)
	}
	copy, _, _ := fixture(t)
	if e = Init(copy, c, data); e != nil {
		t.Fatal(e)
	}
	v, e := Get(copy, "alice")
	if e != nil || !v.Record.Registration.Disputed {
		t.Fatal("dispute lost", e)
	}
	if e = Init(copy, c, nil); e == nil {
		t.Fatal("existing registry reset")
	}
	data2, _ := Export(copy)
	if !bytes.Equal(data, data2) {
		t.Fatal("non-deterministic restore")
	}
	bad := append([]byte(nil), data...)
	bad = append(bad, []byte(" {}")...)
	other, _, _ := fixture(t)
	if e = Init(other, c, bad); e == nil {
		t.Fatal("trailing snapshot accepted")
	}
}

type failingStore struct {
	kv.Store
	n int
}
type failingWriter struct {
	kv.Writer
	n *int
}

func (w failingWriter) Put(k, v []byte) error {
	*w.n--
	if *w.n == 0 {
		return errors.New("injected write failure")
	}
	return w.Writer.Put(k, v)
}
func (s failingStore) Update(fn func(kv.Writer) error) error {
	n := s.n
	return s.Store.Update(func(w kv.Writer) error { return fn(failingWriter{w, &n}) })
}
func TestEveryWriteFailureRollsBack(t *testing.T) {
	for _, finalize := range []bool{false, true} {
		for n := 1; n <= 3; n++ {
			t.Run(fmt.Sprintf("finalize=%t/write=%d", finalize, n), func(t *testing.T) {
				s, c, b := fixture(t)
				initRegistry(t, s, c)
				if finalize {
					Request(s, c.ChainID, "alice", b)
				}
				before, _ := Export(s)
				port := failingStore{s, n}
				var e error
				if finalize {
					_, e = Finalize(port, c.ChainID, "generator", 1, c.Entries[0], b, head(), 1, true)
				} else {
					_, e = Request(port, c.ChainID, "alice", b)
				}
				if e == nil {
					t.Fatal("fault not reached")
				}
				after, _ := Export(s)
				if !bytes.Equal(before, after) {
					t.Fatal("partial state escaped")
				}
			})
		}
	}
}
