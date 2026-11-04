package types

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/cosmos/gogoproto/proto"
)

func TestSnapshotDigestMatchesD10PreparedControlScope(t *testing.T) {
	data, e := os.ReadFile("testdata/registry-regtest.json")
	if e != nil {
		t.Fatal(e)
	}
	var fragment struct {
		Config struct {
			Genesis []byte   `json:"bitcoin_genesis"`
			Scripts [][]byte `json:"control_scripts"`
		} `json:"config"`
	}
	if e = json.Unmarshal(data, &fragment); e != nil {
		t.Fatal(e)
	}
	// Archived D10 prepared-scripts.log.txt uses these same three public scripts.
	got, e := ControlScriptDigest(fragment.Config.Genesis, fragment.Config.Scripts)
	if e != nil {
		t.Fatal(e)
	}
	if hex.EncodeToString(got) != "bff6daa1ac8f4ccf87fe5562ec9f9a9e16c5685183be7886fc7b0feb4030d8a7" {
		t.Fatalf("D10 scope changed: %x", got)
	}
	reversed := append([][]byte(nil), fragment.Config.Scripts...)
	reversed[0], reversed[2] = reversed[2], reversed[0]
	other, e := ControlScriptDigest(fragment.Config.Genesis, reversed)
	if e != nil || !bytes.Equal(got, other) {
		t.Fatal(e)
	}
	for _, scripts := range [][][]byte{nil, {nil}, {reversed[0], reversed[0]}} {
		if _, e = ControlScriptDigest(fragment.Config.Genesis, scripts); e == nil {
			t.Fatal("invalid script set accepted")
		}
	}
	ref := &RegistrySnapshotRef{NaxaChainId: "naxa-test", Network: "regtest", BitcoinGenesis: fragment.Config.Genesis, NaxaHeight: 2, NaxaBlockId: bytes.Repeat([]byte{1}, 32), RegistryVersion: 1, SnapshotDigest: bytes.Repeat([]byte{2}, 32), ControlScriptDigest: got}
	for _, m := range []proto.Message{ref, &QueryRegistrySnapshotRequest{Snapshot: ref}, &QueryRegistryChangesRequest{Snapshot: ref, ToVersion: 1}, &QueryLookupScriptRequest{Script: reversed[0], Snapshot: ref}} {
		encoded, e := proto.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		copy := proto.Clone(m)
		copy.Reset()
		if e = proto.Unmarshal(encoded, copy); e != nil || !proto.Equal(m, copy) {
			t.Fatal("snapshot wire mismatch", e)
		}
	}
}
