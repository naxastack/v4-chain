package headers

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func TestRejectCorruptImportBeforeWriting(t *testing.T) {
	c := fresh(t)
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	submit(t, c, a)
	data, e := c.Export()
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"format", "tip", "height", "duplicate", "missing-parent", "bad-pow", "bad-recovery", "unknown-field"} {
		t.Run(kind, func(t *testing.T) {
			var snap snapshot
			if e := json.Unmarshal(data, &snap); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "format":
				snap.Metadata.Format++
			case "tip":
				snap.Metadata.Tip.Hash[0] ^= 1
			case "height":
				snap.Headers[1].Height++
			case "duplicate":
				snap.Headers = append(snap.Headers, snap.Headers[1])
			case "missing-parent":
				snap.Headers = snap.Headers[1:]
			case "bad-pow":
				snap.Headers[1].Header[72] = 0
				snap.Headers[1].Header[73] = 0
				snap.Headers[1].Header[74] = 0
				snap.Headers[1].Header[75] = 0
			case "bad-recovery":
				snap.Metadata.RecoveryTime = testNow.Unix()
				snap.Metadata.RecoveryBatch = [][]byte{raw(a)}
			}
			bad, e := json.Marshal(snap)
			if e != nil {
				t.Fatal(e)
			}
			if kind == "unknown-field" {
				bad = append([]byte(`{"Surprise":1,`), bad[1:]...)
			}
			s := openDisk(t, t.TempDir())
			if _, e = Import(bad, s, testNow); e == nil {
				t.Fatal("corrupt import accepted")
			}
			if e = s.View(func(r kv.Reader) error {
				v, e := r.Get(metaKey)
				if e != nil || v != nil {
					t.Fatal("failed import wrote metadata")
				}
				return r.ForEach(nodePrefix, func([]byte, []byte) error { t.Fatal("failed import wrote headers"); return nil })
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestStoreCorruptionDoesNotReinitialize(t *testing.T) {
	for _, kind := range []string{"missing-meta", "bad-node", "missing-node", "config"} {
		t.Run(kind, func(t *testing.T) {
			s := openDisk(t, t.TempDir())
			c, e := Open(testConfig(), s, testNow)
			if e != nil {
				t.Fatal(e)
			}
			a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
			submit(t, c, a)
			if e = s.Update(func(w kv.Writer) error {
				switch kind {
				case "missing-meta":
					return w.Delete(metaKey)
				case "bad-node":
					return w.Put(nodeKey(a.BlockHash()), []byte("broken"))
				case "missing-node":
					return w.Delete(nodeKey(a.BlockHash()))
				default:
					var m metadata
					b, e := w.Get(metaKey)
					if e != nil {
						return e
					}
					if e = json.Unmarshal(b, &m); e != nil {
						return e
					}
					m.Config.Network = "other"
					b, e = json.Marshal(m)
					if e != nil {
						return e
					}
					return w.Put(metaKey, b)
				}
			}); e != nil {
				t.Fatal(e)
			}
			if _, e = Open(testConfig(), s, testNow); e == nil {
				t.Fatal("corruption was silently repaired")
			}
		})
	}
}
func TestDurableHeadersAcrossAbruptExit(t *testing.T) {
	for _, point := range []string{"before-write", "after-sync"} {
		t.Run(point, func(t *testing.T) {
			path := t.TempDir()
			s := openDisk(t, path)
			if _, e := Open(testConfig(), s, testNow); e != nil {
				t.Fatal(e)
			}
			if e := s.Close(); e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestHeaderCrashHelper$")
			cmd.Env = append(os.Environ(), "NAXA_HEADER_CRASH="+point, "NAXA_HEADER_PATH="+path)
			out, e := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(e, &exit) || exit.ExitCode() != 41 {
				t.Fatalf("helper: %v %s", e, out)
			}
			c, e := Open(testConfig(), openDisk(t, path), testNow)
			if e != nil {
				t.Fatal(e)
			}
			want := int32(0)
			if point == "after-sync" {
				want = 1
			}
			if c.Tip().Height != want {
				t.Fatal("inconsistent crash recovery")
			}
		})
	}
}
func TestHeaderCrashHelper(t *testing.T) {
	point := os.Getenv("NAXA_HEADER_CRASH")
	if point == "" {
		t.Skip("subprocess-only crash helper")
	}
	if point != "before-write" && point != "after-sync" {
		t.Fatal("unknown crash point")
	}
	s := openDisk(t, os.Getenv("NAXA_HEADER_PATH"))
	c, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if point == "after-sync" {
		submit(t, c, mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1))
	}
	os.Exit(41)
}
