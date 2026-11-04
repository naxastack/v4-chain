package neutrinobackend

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/lightninglabs/neutrino/headerfs"
)

func TestWrongNetworkCacheRejectedWithoutMutation(t *testing.T) {
	dir := testStateDir(t)
	db, err := walletdb.Create("bdb", filepath.Join(dir, "filters.db"), true, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// Only construct the two mainnet stores: no service, network or DNS.
	blockStore, err := headerfs.NewBlockHeaderStore(dir, db, &chaincfg.MainNetParams)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	filterStore, err := headerfs.NewFilterHeaderStore(dir, db, headerfs.RegularFilter, &chaincfg.MainNetParams, nil)
	if err != nil {
		blockStore.(io.Closer).Close()
		db.Close()
		t.Fatal(err)
	}
	if err = blockStore.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}
	if err = filterStore.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before := make(map[string][32]byte)
	for _, name := range []string{"filters.db", "block_headers.bin", "reg_filter_headers.bin"} {
		data, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		before[name] = sha256.Sum256(data)
	}
	b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Start(context.Background()); err == nil {
		b.Close()
		t.Fatal("regtest accepted a complete mainnet cache")
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	for name, hash := range before {
		data, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil || sha256.Sum256(data) != hash {
			t.Fatal("wrong-network cache was mutated", name, e)
		}
	}
	if n := headerDescriptors(t, dir); n != 0 {
		t.Fatal("rejected cache leaked headers", n)
	}
}
