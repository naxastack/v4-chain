package headers

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"strings"
	"testing"
)

type noScanStore struct {
	kv.Store
	reads int
}
type countedReader struct {
	kv.Reader
	owner *noScanStore
}

func (r countedReader) Get(k []byte) ([]byte, error) { r.owner.reads++; return r.Reader.Get(k) }
func (countedReader) ForEach([]byte, func([]byte, []byte) error) error {
	panic("online path scanned history")
}
func (s *noScanStore) View(fn func(kv.Reader) error) error {
	return s.Store.View(func(r kv.Reader) error { return fn(countedReader{r, s}) })
}
func TestOnlineOpenAndLookupAreBounded(t *testing.T) {
	s := openDisk(t, t.TempDir())
	c, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	h := chaincfg.RegressionNetParams.GenesisBlock.Header
	for i := 0; i < 1024; i += 128 {
		var batch [][]byte
		for j := 0; j < 128; j++ {
			h = mine(h, uint32(i+j+1))
			batch = append(batch, raw(h))
		}
		if _, e = c.Submit(batch, testNow); e != nil {
			t.Fatal(e)
		}
	}
	port := &noScanStore{Store: s}
	online, e := OpenTrusted(testConfig(), port, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if n, e := online.Confirmations(h.BlockHash()); e != nil || n != 1 {
		t.Fatal(e)
	}
	if port.reads > 10 {
		t.Fatalf("status cost grew with history: %d", port.reads)
	}
	next := mine(h, 222)
	if _, e = online.Submit([][]byte{raw(next)}, testNow); e != nil {
		t.Fatal(e)
	}
	if port.reads > 40 {
		t.Fatalf("single insertion loaded too much: %d", port.reads)
	}
	full, e := OpenExisting(testConfig(), s, testNow)
	if e != nil || full.Tip() != online.Tip() {
		t.Fatal("online/full state diverged", e)
	}
}
func TestOnlineReorgAndRecoveryMatchFullAudit(t *testing.T) {
	s := openDisk(t, t.TempDir())
	c, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	aa := mine(a, 2)
	b := mine(g, 3)
	bb := mine(b, 4)
	bbb := mine(bb, 5)
	submit(t, c, a, aa)
	online, e := OpenTrusted(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	submit(t, online, b, bb, bbb)
	if _, e = online.Confirmations(a.BlockHash()); e != ErrNotCanonical {
		t.Fatal(e)
	}
	full, e := OpenExisting(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	x, _ := online.Export()
	y, _ := full.Export()
	if string(x) != string(y) {
		t.Fatal("full/online export differ")
	}
}

func TestLegacySnapshotImportsAndDatabaseIsNotReset(t *testing.T) {
	c := fresh(t)
	submit(t, c, mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1))
	legacy := c.snapshot()
	legacy.Metadata.Format = 1
	legacy.Metadata.Count = 0
	for i := range legacy.Headers {
		legacy.Headers[i].Work = nil
	}
	data, e := json.Marshal(legacy)
	if e != nil {
		t.Fatal(e)
	}
	s := openDisk(t, t.TempDir())
	migrated, e := Import(data, s, testNow)
	if e != nil || migrated.Tip() != c.Tip() {
		t.Fatal("legacy snapshot import", e)
	}
	if _, e = OpenTrusted(testConfig(), s, testNow); e != nil {
		t.Fatal("legacy import did not construct v2 indexes", e)
	}
	old := openDisk(t, t.TempDir())
	meta, e := json.Marshal(legacy.Metadata)
	if e != nil {
		t.Fatal(e)
	}
	if e = old.Update(func(w kv.Writer) error {
		for _, r := range legacy.Headers {
			var h wire.BlockHeader
			if e := h.Deserialize(bytes.NewReader(r.Header)); e != nil {
				return e
			}
			value := make([]byte, 4, 84)
			binary.BigEndian.PutUint32(value, uint32(r.Height))
			value = append(value, r.Header...)
			if e := w.Put(nodeKey(h.BlockHash()), value); e != nil {
				return e
			}
		}
		return w.Put(metaKey, meta)
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = Open(testConfig(), old, testNow); e == nil || !strings.Contains(e.Error(), "legacy") {
		t.Fatal("legacy database was silently initialized", e)
	}
	if e = old.View(func(r kv.Reader) error {
		b, e := r.Get(metaKey)
		if !bytes.Equal(meta, b) {
			t.Fatal("legacy database changed")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
