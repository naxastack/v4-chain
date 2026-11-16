package registry

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"os"
	"testing"
)

func testPage() Page {
	g := chaincfg.RegressionNetParams.GenesisHash
	s := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	return Page{Snapshot: Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: Digest(g[:], [][]byte{s})}, Anchor: Point{Hash: g[:]}, Controls: [][]byte{s}, Addresses: []Address{{ID: 1, Script: s, Recipient: "alice", Status: "Registered", ScanStartBlock: Point{Hash: g[:]}}}, Total: 1}
}
func TestSnapshotPageIsAnOwnedCompleteSnapshot(t *testing.T) {
	p := testPage()
	index, e := NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	q, e := index.SnapshotPage()
	if e != nil {
		t.Fatal(e)
	}
	q.Controls[0][2] ^= 1
	q.Addresses[0].Recipient = "changed"
	q.Snapshot.Genesis[0] ^= 1
	again, e := index.SnapshotPage()
	if e != nil {
		t.Fatal(e)
	}
	if !same(p, again) {
		t.Fatal("returned snapshot aliases private index state")
	}
	var missing *Index
	if _, e = missing.SnapshotPage(); e == nil {
		t.Fatal("nil index accepted")
	}
}
func TestSnapshotChecksAndOwnership(t *testing.T) {
	for _, kind := range []string{"chain", "genesis", "digest", "missing", "duplicate", "script", "status", "id", "start-hash"} {
		t.Run(kind, func(t *testing.T) {
			p := testPage()
			switch kind {
			case "chain":
				p.Snapshot.ChainID = "other"
			case "genesis":
				p.Snapshot.Genesis = nil
			case "digest":
				p.Snapshot.ControlDigest[0] ^= 1
			case "missing":
				p.Addresses = nil
			case "duplicate":
				p.Controls = append(p.Controls, p.Controls[0])
			case "script":
				p.Addresses[0].Script = []byte{0}
			case "status":
				p.Addresses[0].Status = "Requested"
			case "id":
				p.Addresses[0].ID = 2
			case "start-hash":
				p.Addresses[0].ScanStartBlock.Hash = nil
			}
			if _, e := NewIndex("naxa-test", p); e == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
	p := testPage()
	index, e := NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	original := bytes.Clone(p.Controls[0])
	p.Addresses[0].Script[2] ^= 1
	if _, ok := index.Lookup(original); !ok {
		t.Fatal("index retained mutable caller state")
	}
}
func TestDigestGolden(t *testing.T) {
	data, e := os.ReadFile("testdata/registry-regtest.json")
	if e != nil {
		t.Fatal(e)
	}
	var config struct {
		Config struct {
			Genesis  []byte   `json:"bitcoin_genesis"`
			Controls [][]byte `json:"control_scripts"`
		} `json:"config"`
	}
	if e = json.Unmarshal(data, &config); e != nil {
		t.Fatal(e)
	}
	if got := hex.EncodeToString(Digest(config.Config.Genesis, config.Config.Controls)); got != "bff6daa1ac8f4ccf87fe5562ec9f9a9e16c5685183be7886fc7b0feb4030d8a7" {
		t.Fatal("D10/D11 golden mismatch", got)
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	var scripts [][]byte
	for _, n := range []byte{1, 2, 3} {
		scripts = append(scripts, append([]byte{0, 20}, bytes.Repeat([]byte{n}, 20)...))
	}
	if got := hex.EncodeToString(Digest(g[:], scripts)); len(got) != 64 {
		t.Fatal(got)
	}
	if !bytes.Equal(Digest(g[:], scripts), Digest(g[:], [][]byte{scripts[2], scripts[0], scripts[1]})) {
		t.Fatal("order-dependent control digest")
	}
}

type pageSource struct {
	pages []Page
	n     int
	mixed bool
}

func (s *pageSource) Page(_ context.Context, ref *Ref, key []byte) (Page, error) {
	p := s.pages[s.n]
	s.n++
	if s.n > 1 && (ref == nil || len(key) == 0) {
		panic("missing fixed ref/cursor")
	}
	return p, nil
}
func TestFixedPagingRejectsMixedOrTruncated(t *testing.T) {
	p := testPage()
	p.Next = []byte{1}
	q := p
	q.Next = nil
	q.Addresses = nil
	for _, bad := range []bool{false, true} {
		source := &pageSource{pages: []Page{p, q}}
		if bad {
			source.pages[1].Snapshot.Height++
		}
		_, e := Load(context.Background(), source, "naxa-test")
		if !bad && e != nil {
			t.Fatal(e)
		}
		if bad && e == nil {
			t.Fatal("mixed snapshot accepted")
		}
	}
	p.Next = nil
	p.Addresses = nil
	if _, e := Load(context.Background(), &pageSource{pages: []Page{p}}, "naxa-test"); e == nil {
		t.Fatal("truncated snapshot accepted")
	}
}
