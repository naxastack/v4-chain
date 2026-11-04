package headers

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"testing"

	"github.com/btcsuite/btcd/wire"
)

func TestMainnetGenesisThroughFirstDifficultyIncrease(t *testing.T) {
	packed, e := os.ReadFile("testdata/mainnet-genesis-32256.bin.gz")
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(packed)
	if hex.EncodeToString(sum[:]) != "d8df21a0aa504fb7f9ffbcecf86ba32b34e3007d86d51348762fab3411aecd13" {
		t.Fatal("historical fixture hash changed")
	}
	r, e := gzip.NewReader(bytes.NewReader(packed))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	raw, e := io.ReadAll(io.LimitReader(r, 32257*80+1))
	if e != nil || len(raw) != 32257*80 {
		t.Fatal("historical fixture length", e)
	}
	cfg := testConfig()
	cfg.Network = "mainnet"
	c, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	for start := 1; start <= 32256; start += 128 {
		var batch [][]byte
		for h := start; h < start+128 && h < 32256; h++ {
			batch = append(batch, raw[h*80:(h+1)*80])
		}
		if _, e = c.Submit(batch, testNow); e != nil {
			t.Fatalf("historical batch start=%d: %v", start, e)
		}
	}
	// Exercise the real retarget through the bounded online path too, not only
	// the full in-memory verifier. Imported state is fully validated first.
	before, e := c.Export()
	if e != nil {
		t.Fatal(e)
	}
	disk := openDisk(t, t.TempDir())
	if _, e = Import(before, disk, testNow); e != nil {
		t.Fatal(e)
	}
	online, e := OpenTrusted(cfg, &noScanStore{Store: disk}, testNow)
	if e != nil {
		t.Fatal(e)
	}
	final := [][]byte{raw[32256*80:]}
	if _, e = online.Submit(final, testNow); e != nil {
		t.Fatal("online historical retarget", e)
	}
	if _, e = c.Submit(final, testNow); e != nil {
		t.Fatal(e)
	}
	if online.Tip() != c.Tip() {
		t.Fatal("online/full historical retarget diverged")
	}
	if c.Tip().Height != 32256 || c.Tip().Hash.String() != "000000004f2886a170adb7204cb0c7a824217dd24d11a74423d564c4e0904967" {
		t.Fatal("wrong historical tip")
	}
	var last wire.BlockHeader
	if e = last.Deserialize(bytes.NewReader(raw[32256*80:])); e != nil {
		t.Fatal(e)
	}
	if last.Bits != 0x1d00d86a {
		t.Fatalf("missing real difficulty increase: %08x", last.Bits)
	}
	// Full restore recomputes every ancestor and work, rather than trusting tip.
	snapshot, e := c.Export()
	if e != nil {
		t.Fatal(e)
	}
	restored, e := Import(snapshot, openDisk(t, t.TempDir()), testNow)
	if e != nil || restored.Tip() != c.Tip() {
		t.Fatal("historical snapshot restore", e)
	}
	t.Logf("32257 real headers from genesis; end=%s bits=%08x", last.BlockHash(), last.Bits)
}
