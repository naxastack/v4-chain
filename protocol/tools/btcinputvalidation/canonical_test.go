package btcinputvalidation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/cosmos/gogoproto/proto"
	w "github.com/dydxprotocol/v4-chain/protocol/tools/btcinputvalidation/wiretypes/naxa/btc/validation/v1"
)

type vector struct {
	Name   string
	Length int
	Body   string
	Digest string
}

func sequence(start byte) []byte {
	result := make([]byte, 32)
	for i := range result {
		result[i] = start + byte(i)
	}
	return result
}

func decodeHex(value string) []byte {
	result, err := hex.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return result
}

func digest(domain string, body []byte) []byte {
	result := sha256.Sum256(append(append([]byte(domain), 0), body...))
	return result[:]
}

func fixtures(t *testing.T) ([]vector, map[string]proto.Message) {
	t.Helper()
	data, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []vector
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 6 {
		t.Fatal("expected six independent documented vectors")
	}
	script := &w.ScriptSetPayload{
		BitcoinGenesis: sequence(0), Version: 1,
		Scripts: [][]byte{append([]byte{0, 20}, bytes.Repeat([]byte{0xaa}, 20)...), append([]byte{0, 20}, bytes.Repeat([]byte{0xbb}, 20)...)},
	}
	scope := &w.ScopePayload{
		NaxaChainId: "naxa-btc-scan-regtest-1", BitcoinGenesis: sequence(0),
		HeaderBase: &w.Position{Hash: sequence(0)}, ScanAnchor: &w.Position{Hash: sequence(0)},
		ControlScriptDigest: decodeHex(vectors[0].Digest), RegistryVersion: 1, RuleVersion: 1,
		Block: &w.Position{Height: 1, Hash: sequence(0x20)}, ParentHash: sequence(0),
		PreviousScopeId: bytes.Repeat([]byte{0x44}, 32),
	}
	e0 := &w.ObservedEvent{Evidence: &w.EvidenceRef{BlockHash: sequence(0x20), Txid: sequence(0x40)}, Kind: 1}
	e1 := &w.ObservedEvent{Evidence: &w.EvidenceRef{BlockHash: sequence(0x20), TxIndex: 1, Txid: sequence(0x60)}}
	e2 := &w.ObservedEvent{Evidence: &w.EvidenceRef{BlockHash: sequence(0x20), TxIndex: 1, Txid: sequence(0x60)}, Kind: 1, IoIndex: 2}
	manifest := func(events ...*w.ObservedEvent) *w.ManifestPayload {
		return &w.ManifestPayload{ScopeId: decodeHex(vectors[1].Digest), Events: events}
	}
	return vectors, map[string]proto.Message{
		"G-SCRIPT": script, "G-SCOPE": scope, "G-EMPTY": manifest(),
		"G-RECEIVE": manifest(e0), "G-SPEND": manifest(e1), "G-MULTI": manifest(e0, e1, e2),
	}
}

func TestDocumentedGoldenVectors(t *testing.T) {
	vectors, messages := fixtures(t)
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			body, err := Canonical(messages[v.Name])
			if err != nil {
				t.Fatal(err)
			}
			if len(body) != v.Length || hex.EncodeToString(body) != v.Body {
				t.Fatalf("body mismatch: %x", body)
			}
			domain := "naxa/btc/phase1/manifest/v1"
			if v.Name == "G-SCRIPT" {
				domain = "naxa/btc/phase1/scripts/v1"
			}
			if v.Name == "G-SCOPE" {
				domain = "naxa/btc/phase1/scope/v1"
			}
			if hex.EncodeToString(digest(domain, body)) != v.Digest {
				t.Fatal("digest mismatch")
			}
			if err := CheckCanonical(body, proto.Clone(messages[v.Name])); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIndependentProtocRoundTrip(t *testing.T) {
	vectors, messages := fixtures(t)
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			body := decodeHex(v.Body)
			typ := proto.MessageName(messages[v.Name])
			decode := exec.Command("protoc", "--proto_path=proto", "--decode="+typ, "proto/naxa/btc/validation/v1/phase1.proto")
			decode.Stdin = bytes.NewReader(body)
			text, err := decode.Output()
			if err != nil {
				t.Fatalf("independent decode: %v", err)
			}
			encode := exec.Command("protoc", "--proto_path=proto", "--encode="+typ, "proto/naxa/btc/validation/v1/phase1.proto")
			encode.Stdin = bytes.NewReader(text)
			back, err := encode.Output()
			if err != nil || !bytes.Equal(body, back) {
				t.Fatalf("independent encode mismatch: %v", err)
			}
		})
	}
}

func TestCanonicalRejectsMalformedPayloads(t *testing.T) {
	_, m := fixtures(t)
	base := m["G-SCRIPT"].(*w.ScriptSetPayload)
	for _, tc := range []struct {
		name   string
		mutate func(*w.ScriptSetPayload)
	}{
		{"short_genesis", func(p *w.ScriptSetPayload) { p.BitcoinGenesis = p.BitcoinGenesis[:31] }},
		{"unsupported_version", func(p *w.ScriptSetPayload) { p.Version = 2 }},
		{"duplicate_script", func(p *w.ScriptSetPayload) { p.Scripts = append(p.Scripts, p.Scripts[0]) }},
		{"empty_script", func(p *w.ScriptSetPayload) { p.Scripts[0] = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := proto.Clone(base).(*w.ScriptSetPayload)
			tc.mutate(p)
			if _, err := Canonical(p); err == nil {
				t.Fatal("malformed payload accepted")
			}
		})
	}
	manifest := m["G-MULTI"].(*w.ManifestPayload)
	for _, tc := range []struct {
		name   string
		mutate func(*w.ManifestPayload)
	}{
		{"missing_evidence", func(p *w.ManifestPayload) { p.Events[0].Evidence = nil }},
		{"short_txid", func(p *w.ManifestPayload) { p.Events[0].Evidence.Txid = nil }},
		{"invalid_kind", func(p *w.ManifestPayload) { p.Events[0].Kind = 2 }},
		{"duplicate_event", func(p *w.ManifestPayload) { p.Events = append(p.Events, p.Events[0]) }},
		{"position_conflict", func(p *w.ManifestPayload) { p.Events[2].Evidence.Txid = sequence(0x80) }},
		{"too_many_events", func(p *w.ManifestPayload) { p.Events = make([]*w.ObservedEvent, 4097) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := proto.Clone(manifest).(*w.ManifestPayload)
			tc.mutate(p)
			if _, err := Canonical(p); err == nil {
				t.Fatal("malformed manifest accepted")
			}
		})
	}
	scope := proto.Clone(m["G-SCOPE"]).(*w.ScopePayload)
	scope.HeaderBase = nil
	if _, err := Canonical(scope); err == nil {
		t.Fatal("missing nested position accepted")
	}
}

func TestSortingDoesNotMutateCaller(t *testing.T) {
	v, m := fixtures(t)
	p := proto.Clone(m["G-MULTI"]).(*w.ManifestPayload)
	p.Events[0], p.Events[2] = p.Events[2], p.Events[0]
	body, err := Canonical(p)
	if err != nil || hex.EncodeToString(body) != v[5].Body {
		t.Fatal("events not normalized")
	}
	if p.Events[0].IoIndex != 2 {
		t.Fatal("caller mutated")
	}
	s := proto.Clone(m["G-SCRIPT"]).(*w.ScriptSetPayload)
	s.Scripts[0], s.Scripts[1] = s.Scripts[1], s.Scripts[0]
	body, err = Canonical(s)
	if err != nil || hex.EncodeToString(body) != v[0].Body {
		t.Fatal("scripts not normalized")
	}
}

func TestRejectNonCanonicalWireBytes(t *testing.T) {
	v, m := fixtures(t)
	body := decodeHex(v[0].Body)
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"unknown", append(append([]byte{}, body...), 0x78, 1)},
		{"duplicate_scalar", append(append([]byte{}, body...), 0x10, 1)},
		{"explicit_zero", append(append([]byte{}, decodeHex(v[1].Body)...), 0x40, 0)},
		{"nonminimal_varint", bytes.Replace(body, []byte{0x10, 1}, []byte{0x10, 0x81, 0}, 1)},
		{"truncated", body[:len(body)-1]},
		{"oversized", make([]byte, (1<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := proto.Clone(m["G-SCRIPT"])
			if tc.name == "explicit_zero" {
				message = proto.Clone(m["G-SCOPE"])
			}
			if err := CheckCanonical(tc.raw, message); err == nil {
				t.Fatal("noncanonical bytes accepted")
			}
		})
	}
	unsorted := proto.Clone(m["G-MULTI"]).(*w.ManifestPayload)
	unsorted.Events[0], unsorted.Events[2] = unsorted.Events[2], unsorted.Events[0]
	raw, err := proto.Marshal(unsorted)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckCanonical(raw, &w.ManifestPayload{}); err == nil {
		t.Fatal("unsorted wire accepted")
	}
}

func TestScopeDomainSeparation(t *testing.T) {
	_, m := fixtures(t)
	base := m["G-SCOPE"].(*w.ScopePayload)
	body, err := Canonical(base)
	if err != nil {
		t.Fatal(err)
	}
	domain := "naxa/btc/phase1/scope/v1"
	want := digest(domain, body)
	for _, tc := range []struct {
		name   string
		mutate func(*w.ScopePayload)
	}{
		{"chain", func(p *w.ScopePayload) { p.NaxaChainId += "-other" }},
		{"genesis", func(p *w.ScopePayload) { p.BitcoinGenesis[0] ^= 1 }},
		{"registry", func(p *w.ScopePayload) { p.RegistryVersion++ }},
		{"epoch", func(p *w.ScopePayload) { p.ObserverEpoch++ }},
		{"control", func(p *w.ScopePayload) { p.ControlScriptDigest[0] ^= 1 }},
		{"position", func(p *w.ScopePayload) { p.Block.Hash[0] ^= 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := proto.Clone(base).(*w.ScopePayload)
			tc.mutate(p)
			got, err := Canonical(p)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(want, digest(domain, got)) {
				t.Fatal("domain input not bound")
			}
		})
	}
	if bytes.Equal(want, digest(strings.ReplaceAll(domain, "scope", "manifest"), body)) {
		t.Fatal("domain not separated")
	}
}
