package headers

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	disk "github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

var testNow = time.Unix(2000000000, 0)

func testConfig() Config {
	return Config{Network: "regtest", MaxBatch: 128, MaxRecords: 100000, MaxRollback: 128}
}
func openDisk(t *testing.T, path string) *disk.Store {
	t.Helper()
	s, e := disk.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type failingStore struct {
	kv.Store
	fail bool
}

func (s *failingStore) Update(fn func(kv.Writer) error) error {
	return s.Store.Update(func(w kv.Writer) error {
		if e := fn(w); e != nil {
			return e
		}
		if s.fail {
			return errors.New("injected failure after staged writes")
		}
		return nil
	})
}
func TestPersistentReorgAndRoundTrip(t *testing.T) {
	path := t.TempDir()
	s := openDisk(t, path)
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
	submit(t, c, b, bb, bbb)
	want := c.Tip()
	before, e := c.Export()
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s = openDisk(t, path)
	c, e = Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if c.Tip() != want {
		t.Fatal("reopen lost tip")
	}
	if _, e = c.Confirmations(a.BlockHash()); !errors.Is(e, ErrNotCanonical) {
		t.Fatal(e)
	}
	after, e := c.Export()
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("non-deterministic export")
	}
	other := openDisk(t, t.TempDir())
	imported, e := Import(before, other, testNow)
	if e != nil || imported.Tip() != want {
		t.Fatalf("import %v", e)
	}
	if _, e = Import(before, other, testNow); e == nil {
		t.Fatal("overwrote occupied store")
	}
	if _, e = Import(append(before, []byte(" garbage")...), openDisk(t, t.TempDir()), testNow); e == nil {
		t.Fatal("accepted trailing snapshot")
	}
}
func TestPersistentFailureAndStaleWriter(t *testing.T) {
	s := openDisk(t, t.TempDir())
	fault := &failingStore{Store: s}
	c, e := Open(testConfig(), fault, testNow)
	if e != nil {
		t.Fatal(e)
	}
	stale, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	old := c.Tip()
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	fault.fail = true
	if _, e = c.Submit([][]byte{raw(a)}, testNow); e == nil {
		t.Fatal("injected write succeeded")
	}
	if c.Tip() != old {
		t.Fatal("memory advanced before commit")
	}
	check, e := Open(testConfig(), s, testNow)
	if e != nil || check.Tip() != old {
		t.Fatalf("disk advanced %v", e)
	}
	fault.fail = false
	c, e = Open(testConfig(), fault, testNow)
	if e != nil {
		t.Fatal(e)
	}
	submit(t, c, a)
	if _, e = stale.Submit([][]byte{raw(a)}, testNow); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale writer: %v", e)
	}
	if stale.Ready() {
		t.Fatal("stale instance stayed ready")
	}
}
func TestRecoveryPersistsAndWriteFailureDoesNotLatch(t *testing.T) {
	path := t.TempDir()
	s := openDisk(t, path)
	fault := &failingStore{Store: s}
	cfg := testConfig()
	cfg.MaxRecords = 1
	c, e := Open(cfg, fault, testNow)
	if e != nil {
		t.Fatal(e)
	}
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	fault.fail = true
	if _, e = c.Submit([][]byte{raw(a)}, testNow); e == nil || errors.Is(e, ErrRecoveryRequired) {
		t.Fatalf("wrong write failure %v", e)
	}
	if c.recovery {
		t.Fatal("uncommitted recovery latched")
	}
	if c.Ready() {
		t.Fatal("write error did not fail closed")
	}
	fault.fail = false
	c, e = Open(cfg, fault, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Submit([][]byte{raw(a)}, testNow); !errors.Is(e, ErrRecoveryRequired) {
		t.Fatal(e)
	}
	data, e := c.Export()
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	c, e = Open(cfg, openDisk(t, path), testNow)
	if e != nil || c.Ready() {
		t.Fatalf("recovery lost on reopen: %v", e)
	}
	copy, e := Import(data, openDisk(t, t.TempDir()), testNow)
	if e != nil || copy.Ready() {
		t.Fatalf("recovery lost on import: %v", e)
	}
}
func TestStoreValidationAndClosedWrite(t *testing.T) {
	s := openDisk(t, t.TempDir())
	c, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	wrong := testConfig()
	wrong.Network = "mainnet"
	if _, e = Open(wrong, s, testNow); e == nil {
		t.Fatal("accepted network mismatch")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	old := c.Tip()
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e = c.Submit([][]byte{raw(a)}, testNow); e == nil || c.Tip() != old {
		t.Fatal("closed store advanced state")
	}
}

type uncertainStore struct {
	kv.Store
	fail bool
}

func (s *uncertainStore) Update(fn func(kv.Writer) error) error {
	e := s.Store.Update(fn)
	if e == nil && s.fail {
		return errors.New("injected error after successful durable commit")
	}
	return e
}
func TestUncertainCommitRequiresReopen(t *testing.T) {
	s := openDisk(t, t.TempDir())
	backend := &uncertainStore{Store: s}
	c, e := Open(testConfig(), backend, testNow)
	if e != nil {
		t.Fatal(e)
	}
	old := c.Tip()
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	backend.fail = true
	if _, e = c.Submit([][]byte{raw(a)}, testNow); !errors.Is(e, ErrStorageUnavailable) {
		t.Fatal(e)
	}
	if c.Tip() != old || c.Ready() {
		t.Fatal("uncertain commit leaked usable memory state")
	}
	if _, e = c.Confirmations(old.Hash); !errors.Is(e, ErrStorageUnavailable) {
		t.Fatal("uncertain state returned confirmations")
	}
	if _, e = c.Export(); !errors.Is(e, ErrStorageUnavailable) {
		t.Fatal("uncertain state exported snapshot")
	}
	reopened, e := Open(testConfig(), s, testNow)
	if e != nil || reopened.Tip().Height != 1 {
		t.Fatalf("durable outcome not recovered %v", e)
	}
}
