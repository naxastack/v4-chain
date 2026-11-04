package tssvalidation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

func publicScalar(n byte) curve.Scalar {
	b := make([]byte, 32)
	b[31] = n
	s, e := strictScalar(b)
	if e != nil {
		panic("public test scalar")
	}
	return s
}
func fixedFixture(t *testing.T) *Fixture {
	t.Helper()
	ids := []party.ID{"A", "B", "C"}
	p := polynomial.NewPolynomial(group, 1, publicScalar(7))
	f := &Fixture{configs: map[party.ID]*frost.Config{}}
	root := publicScalar(7).ActOnBase()
	b, _ := root.MarshalBinary()
	copy(f.root.Point[:], b)
	pub := map[party.ID]curve.Point{}
	shares := map[party.ID]curve.Scalar{}
	for _, id := range ids {
		shares[id] = p.Evaluate(id.Scalar(group))
		pub[id] = shares[id].ActOnBase()
	}
	for _, id := range ids {
		f.configs[id] = cloneConfig(&frost.Config{ID: id, Threshold: 1, PrivateShare: shares[id], PublicKey: root, ChainKey: f.root.ChainCode[:], VerificationShares: party.NewPointMap(pub)})
	}
	if e := validateFixture(f); e != nil {
		t.Fatal(e)
	}
	return f
}
func fixtureClone(f *Fixture) *Fixture {
	q := &Fixture{root: f.root, epoch: f.epoch, configs: map[party.ID]*frost.Config{}}
	for id, c := range f.configs {
		q.configs[id] = cloneConfig(c)
	}
	return q
}

// Full state digest is a private in-memory assertion, never logged or reported.
func stateSnapshot(f *Fixture) [32]byte {
	h := sha256.New()
	h.Write(f.root.Point[:])
	h.Write(f.root.ChainCode[:])
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], f.epoch)
	h.Write(b[:])
	ids := f.IDs()
	h.Write([]byte{byte(len(ids))})
	for _, id := range ids {
		c := f.configs[id]
		h.Write([]byte{byte(len(id))})
		h.Write([]byte(id))
		h.Write([]byte(c.ID))
		binary.BigEndian.PutUint64(b[:], uint64(c.Threshold))
		h.Write(b[:])
		s, _ := c.PrivateShare.MarshalBinary()
		h.Write(s)
		p, _ := pointCopy(c.PublicKey).MarshalBinary()
		h.Write(p)
		h.Write(c.ChainKey)
		mapIDs := []party.ID{}
		for j := range c.VerificationShares.Points {
			mapIDs = append(mapIDs, j)
		}
		sort.Slice(mapIDs, func(i, j int) bool { return mapIDs[i] < mapIDs[j] })
		h.Write([]byte{byte(len(mapIDs))})
		for _, j := range mapIDs {
			h.Write([]byte{byte(len(j))})
			h.Write([]byte(j))
			if c.VerificationShares.Points[j] == nil {
				h.Write([]byte{0})
				continue
			}
			v, _ := pointCopy(c.VerificationShares.Points[j]).MarshalBinary()
			h.Write(v)
		}
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
func signAll(t *testing.T, s *SignerSet, ids []party.ID) {
	t.Helper()
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if _, e := RunThresholdSign(context.Background(), s, []party.ID{ids[i], ids[j]}, [32]byte{1}); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestP0ModuleAndDisclosure(t *testing.T) {
	b, e := os.ReadFile("go.mod")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "v0.7.0-alpha-2025-01-28.0.20250821132310-d489e309bba4") {
		t.Fatal("module identity changed")
	}
	// D18 extracts shared pure derivation, while this legacy fixture deliberately
	// keeps its original public Taurus SDK (not D18's controlled DKG replacement).
	allowed := map[string]bool{
		"replace github.com/dydxprotocol/v4-chain/protocol/tss => ../../tss":                                                     true,
		"replace github.com/dydxprotocol/v4-chain/protocol/tss/third_party/chainlinksecp => ../../tss/third_party/chainlinksecp": true,
		"replace go.dedis.ch/kyber/v3 => ../../tss/third_party/kyber":                                                            true,
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "replace ") && !allowed[line] {
			t.Fatal("unapproved module replacement")
		}
	}
	f := fixedFixture(t)
	p, _ := DerivePath(f.Root(), []uint32{0, 1})
	out, _ := BuildOutput(p)
	s, e := PrepareSigners(f, p, out)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []any{f, s} {
		raw, e := json.Marshal(v)
		if e != nil || string(raw) != "{}" {
			t.Fatal("secret container JSON exposure")
		}
		if !strings.Contains(fmt.Sprint(v), "REDACTED") {
			t.Fatal("secret container formatting")
		}
	}
}
func TestP1MetadataRejection(t *testing.T) {
	for _, mutate := range []func(*Fixture){func(f *Fixture) { f.configs["A"].ChainKey = nil }, func(f *Fixture) { f.configs["A"].ChainKey = make([]byte, 31) }, func(f *Fixture) { f.configs["A"].ChainKey = make([]byte, 33) }, func(f *Fixture) { f.configs["A"].ChainKey[0] ^= 1 }, func(f *Fixture) { f.configs["A"].Threshold = 2 }, func(f *Fixture) { f.configs["A"].ID = "B" }, func(f *Fixture) { f.configs["A"].PublicKey = group.NewBasePoint() }, func(f *Fixture) { delete(f.configs["A"].VerificationShares.Points, "B") }, func(f *Fixture) { f.configs["A"].PrivateShare.Add(publicScalar(1)) }, func(f *Fixture) { f.configs["A"].VerificationShares.Points["B"] = group.NewBasePoint() }} {
		f := fixedFixture(t)
		p, _ := DerivePath(f.Root(), []uint32{0, 1})
		o, _ := BuildOutput(p)
		mutate(f)
		if _, e := PrepareSigners(f, p, o); e == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
}
func TestP2P3CompleteParitySigning(t *testing.T) {
	f := fixedFixture(t)
	before := stateSnapshot(f)
	seen := map[[2]bool]bool{}
	for i := uint32(0); i < 128 && len(seen) < 4; i++ {
		p, e := DerivePath(f.Root(), []uint32{i})
		if e != nil {
			t.Fatal(e)
		}
		o, e := BuildOutput(p)
		if e != nil {
			t.Fatal(e)
		}
		key := [2]bool{o.InternalOdd, o.OutputOdd}
		if seen[key] {
			continue
		}
		s, e := PrepareSigners(f, p, o)
		if e != nil {
			t.Fatal(e)
		}
		signAll(t, s, f.IDs())
		seen[key] = true
	}
	if len(seen) != 4 || stateSnapshot(f) != before {
		t.Fatal("parity coverage or input isolation")
	}
	p1, _ := DerivePath(f.Root(), []uint32{0, 0})
	p2, _ := DerivePath(f.Root(), []uint32{0, 1})
	saved1 := append([]ChildStep(nil), p1.Steps...)
	saved2 := append([]ChildStep(nil), p2.Steps...)
	o, _ := BuildOutput(p1)
	s, e := PrepareSigners(f, p1, o)
	if e != nil {
		t.Fatal(e)
	}
	signAll(t, s, f.IDs())
	if !reflect.DeepEqual(p1.Steps, saved1) || !reflect.DeepEqual(p2.Steps, saved2) || stateSnapshot(f) != before {
		t.Fatal("parent/sibling mutation")
	}
}
func TestP2MultiLevelReferenceAndBoundaries(t *testing.T) {
	f := fixedFixture(t)
	var prefix uint32
	found := false
	for i := uint32(0); i < 128; i++ {
		p, _ := DerivePath(f.Root(), []uint32{i})
		if p.Leaf.Point[0] == 3 {
			prefix = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no odd intermediate")
	}
	p, e := DerivePath(f.Root(), []uint32{prefix, 1, 7})
	if e != nil {
		t.Fatal(e)
	}
	ref := hdkeychain.NewExtendedKey(chaincfg.RegressionNetParams.HDPublicKeyID[:], f.root.Point[:], f.root.ChainCode[:], make([]byte, 4), 0, 0, false)
	for _, i := range []uint32{prefix, 1, 7} {
		ref, e = ref.Derive(i)
		if e != nil {
			t.Fatal(e)
		}
	}
	pk, e := ref.ECPubKey()
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(pk.SerializeCompressed(), p.Leaf.Point[:]) || !bytes.Equal(ref.ChainCode(), p.Leaf.ChainCode[:]) {
		t.Fatal("multi-level CKD mismatch")
	}
	for _, raw := range []string{"fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141", "fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364142", strings.Repeat("ff", 32)} {
		u, _ := hex.DecodeString(raw)
		_, e := derivePath(f.Root(), []uint32{0}, func(b []byte) []byte { copy(b[:32], u); return b })
		if e == nil {
			t.Fatal("invalid offset accepted")
		}
	}
	for _, u := range [][]byte{make([]byte, 32), mustHex("fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364140")} {
		p, e := derivePath(f.Root(), []uint32{0}, func(b []byte) []byte { copy(b[:32], u); copy(b[32:], bytes.Repeat([]byte{0x42}, 32)); return b })
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(p.Leaf.ChainCode[:], bytes.Repeat([]byte{0x42}, 32)) {
			t.Fatal("chain code not updated")
		}
		o, e := BuildOutput(p)
		if e != nil {
			t.Fatal(e)
		}
		s, e := prepareValidatedSigners(f, p, o)
		if e != nil {
			t.Fatal(e)
		}
		signAll(t, s, f.IDs())
		if bytes.Equal(u, make([]byte, 32)) && p.Leaf.Point != f.root.Point {
			t.Fatal("zero offset changed point")
		}
	}
}
func mustHex(s string) []byte {
	b, e := hex.DecodeString(s)
	if e != nil {
		panic("public vector")
	}
	return b
}
func TestStrictPublicParsing(t *testing.T) {
	for _, b := range [][]byte{nil, make([]byte, 31), make([]byte, 33)} {
		if _, e := strictScalar(b); e == nil {
			t.Fatal("scalar length accepted")
		}
	}
	for _, b := range [][]byte{nil, make([]byte, 33), append([]byte{4}, make([]byte, 32)...), append([]byte{2}, bytes.Repeat([]byte{255}, 32)...)} {
		if _, e := strictPoint(b); e == nil {
			t.Fatal("invalid point accepted")
		}
	}
}
func TestP3ZeroTweakAndRepresentation(t *testing.T) {
	f := fixedFixture(t)
	p, _ := DerivePath(f.Root(), []uint32{0, 1})
	o, e := buildOutput(p, func([]byte) []byte { return make([]byte, 32) })
	if e != nil {
		t.Fatal(e)
	}
	s, e := prepareValidatedSigners(f, p, o)
	if e != nil {
		t.Fatal(e)
	}
	signAll(t, s, f.IDs())
	real, _ := BuildOutput(p)
	for _, mutate := range []func(*OutputPlan){func(o *OutputPlan) { o.Address = "bc1-invalid" }, func(o *OutputPlan) { o.Script = append([]byte{0}, o.Script...) }, func(o *OutputPlan) { o.InternalOdd = !o.InternalOdd }, func(o *OutputPlan) { o.Tweak[0] ^= 1 }} {
		bad := real
		bad.Script = bytes.Clone(real.Script)
		mutate(&bad)
		if _, e := PrepareSigners(f, p, bad); e == nil {
			t.Fatal("invalid output representation accepted")
		}
	}
}
func signInputs(t *testing.T) (*SignerSet, []party.ID) {
	t.Helper()
	f := fixedFixture(t)
	p, _ := DerivePath(f.Root(), []uint32{0, 1})
	o, _ := BuildOutput(p)
	s, e := PrepareSigners(f, p, o)
	if e != nil {
		t.Fatal(e)
	}
	return s, []party.ID{"A", "B"}
}
func TestP4InvalidSignersAndResults(t *testing.T) {
	for _, ids := range [][]party.ID{{"A"}, {"A", "A"}, {"A", "Z"}} {
		s, _ := signInputs(t)
		sig, e := RunThresholdSign(context.Background(), s, ids, [32]byte{})
		if e == nil || sig != ([64]byte{}) {
			t.Fatal("invalid signer accepted")
		}
	}
	s, ids := signInputs(t)
	s.configs["A"].PrivateShare.Add(publicScalar(1))
	if sig, e := RunThresholdSign(context.Background(), s, ids, [32]byte{}); e == nil || sig != ([64]byte{}) {
		t.Fatal("wrong share accepted")
	}
	for _, r := range []map[party.ID]interface{}{{"A": 17, "B": 17}, {"A": taproot.Signature(make([]byte, 63)), "B": taproot.Signature(make([]byte, 63))}, {"A": taproot.Signature(make([]byte, 64))}} {
		if _, e := collectSignatures(r, ids, [32]byte{}, [32]byte{}); e == nil {
			t.Fatal("bad SDK result accepted")
		}
	}
	s, ids = signInputs(t)
	valid, e := RunThresholdSign(context.Background(), s, ids, [32]byte{})
	if e != nil {
		t.Fatal(e)
	}
	different := bytes.Clone(valid[:])
	different[63] ^= 1
	if _, e := collectSignatures(map[party.ID]interface{}{"A": taproot.Signature(valid[:]), "B": taproot.Signature(different)}, ids, s.output.Key, [32]byte{}); !errors.Is(e, errSession) {
		t.Fatal("inconsistent SDK results accepted")
	}
	for _, length := range []int{0, 63, 65} {
		if _, e := collectSignatures(map[party.ID]interface{}{"A": taproot.Signature(make([]byte, length)), "B": taproot.Signature(make([]byte, length))}, ids, s.output.Key, [32]byte{}); !errors.Is(e, errSession) {
			t.Fatal("SDK signature length not rejected before verification")
		}
	}
}
func TestP4ValidEncodingTamperAndMessages(t *testing.T) {
	for _, field := range []string{"D_i", "Z_i"} {
		t.Run(field, func(t *testing.T) {
			s, ids := signInputs(t)
			starts := map[party.ID]protocol.StartFunc{}
			for _, id := range ids {
				starts[id] = frost.SignTaproot(s.configs[id], ids, make([]byte, 32))
			}
			touched := false
			mutate := func(m *protocol.Message) *protocol.Message {
				if (field == "D_i" && m.RoundNumber != 2) || (field == "Z_i" && m.RoundNumber != 3) {
					return m
				}
				var content map[string]cbor.RawMessage
				if e := cbor.Unmarshal(m.Data, &content); e != nil {
					t.Fatal(e)
				}
				if _, ok := content[field]; !ok {
					t.Fatal("SDK field not present")
				}
				var replacement any
				if field == "Z_i" {
					v := group.NewScalar()
					if e := cbor.Unmarshal(content[field], v); e != nil {
						t.Fatal(e)
					}
					replacement = v.Add(publicScalar(1))
				} else {
					p := group.NewPoint()
					if e := cbor.Unmarshal(content[field], p); e != nil {
						t.Fatal(e)
					}
					q := p.Add(group.NewBasePoint())
					if q.IsIdentity() {
						q = q.Add(group.NewBasePoint())
					}
					replacement = q
				}
				b, e := cbor.Marshal(replacement)
				if e != nil {
					t.Fatal(e)
				}
				content[field] = b
				m.Data, e = cbor.Marshal(content)
				if e != nil {
					t.Fatal(e)
				}
				touched = true
				return m
			}
			binding, _ := sessionBinding("encoded-tamper", nil)
			if _, e := drive(context.Background(), ids, starts, binding, driveOptions{mutate: mutate}); e == nil || !touched {
				t.Fatal("encoded tamper not exercised/rejected")
			}
		})
	}
	s, ids := signInputs(t)
	starts := map[party.ID]protocol.StartFunc{}
	for i, id := range ids {
		msg := make([]byte, 32)
		msg[0] = byte(i)
		starts[id] = frost.SignTaproot(s.configs[id], ids, msg)
	}
	binding, _ := sessionBinding("message-mismatch", nil)
	if _, e := drive(context.Background(), ids, starts, binding, driveOptions{}); e == nil {
		t.Fatal("different messages accepted")
	}
}
func TestP5LedgerAndTimeout(t *testing.T) {
	ledger := newSessionLedger(2)
	id := [32]byte{1}
	finish, e := ledger.reserve(id[:])
	if e != nil {
		t.Fatal(e)
	}
	if _, e := ledger.reserve(id[:]); e == nil {
		t.Fatal("active ID replay")
	}
	finish()
	finish()
	if _, e := ledger.reserve(id[:]); e == nil {
		t.Fatal("completed ID replay")
	}
	if _, e := ledger.reserve([]byte{1}); e == nil {
		t.Fatal("short binding")
	}
	id2 := [32]byte{2}
	end, e := ledger.reserve(id2[:])
	if e != nil {
		t.Fatal(e)
	}
	end()
	if _, e := ledger.reserve(make([]byte, 32)); !errors.Is(e, ErrResourceBudget) {
		t.Fatal("ledger did not fail closed")
	}
	s, ids := signInputs(t)
	makeStarts := func() map[party.ID]protocol.StartFunc {
		m := map[party.ID]protocol.StartFunc{}
		for _, id := range ids {
			m[id] = frost.SignTaproot(s.configs[id], ids, make([]byte, 32))
		}
		return m
	}
	binding, _ := sessionBinding("cross-session-replay", nil)
	if _, e := drive(context.Background(), ids, makeStarts(), binding, driveOptions{}); e != nil {
		t.Fatal(e)
	}
	if _, e := drive(context.Background(), ids, makeStarts(), binding, driveOptions{}); e == nil {
		t.Fatal("cross-session replay")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	binding, _ = sessionBinding("deadline", nil)
	_, e = drive(ctx, ids, makeStarts(), binding, driveOptions{mutate: func(m *protocol.Message) *protocol.Message { time.Sleep(2 * time.Millisecond); return m }})
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("deadline not propagated")
	}
	binding, _ = sessionBinding("failed-session-terminal", nil)
	if _, e := drive(context.Background(), ids, makeStarts(), binding, driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.SSID = []byte("wrong"); return m }}); e == nil {
		t.Fatal("failed session accepted")
	}
	if _, e := drive(context.Background(), ids, makeStarts(), binding, driveOptions{}); e == nil {
		t.Fatal("failed session ID replay")
	}
	for _, b := range []struct{ n, size, queued, total int }{{1025, 1, 1, 1}, {1, 16385, 1, 1}, {1, 1, 65, 1}, {1, 1, 1, 1048577}} {
		if checkSessionBudget(b.n, b.size, b.queued, b.total) == nil {
			t.Fatal("budget accepted")
		}
	}
	if checkSessionBudget(1024, 16384, 64, 1048576) != nil {
		t.Fatal("exact budget rejected")
	}
}
func TestRRefreshValidationAndRollback(t *testing.T) {
	f := fixedFixture(t)
	before := stateSnapshot(f)
	next, e := RefreshFixture(context.Background(), f)
	if e != nil {
		t.Fatal(e)
	}
	if e := ValidateRefreshResult(context.Background(), f, next, f.IDs()); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Fixture){func(q *Fixture) { q.root.Point[1] ^= 1 }, func(q *Fixture) { q.root.ChainCode[0] ^= 1 }, func(q *Fixture) { q.configs["A"].ChainKey[0] ^= 1 }, func(q *Fixture) { q.configs["A"].Threshold = 2 }, func(q *Fixture) { q.epoch++ }, func(q *Fixture) { delete(q.configs, "C") }, func(q *Fixture) { q.configs["A"].PrivateShare.Add(publicScalar(1)) }} {
		bad := fixtureClone(next)
		change(bad)
		if e := ValidateRefreshResult(context.Background(), f, bad, f.IDs()); e == nil {
			t.Fatal("invalid refresh accepted")
		}
		if stateSnapshot(f) != before {
			t.Fatal("old state changed")
		}
	}
	count := 0
	_, e = refreshSubsetWithHooks(context.Background(), f, f.IDs(), refreshHooks{result: func(q *Fixture) error { count++; *q = *fixtureClone(f); q.epoch = f.epoch + 1; return nil }})
	if !errors.Is(e, errNoShareChange) || count != 3 {
		t.Fatal("zero-update retry contract")
	}
	_, e = refreshSubsetWithHooks(context.Background(), f, f.IDs(), refreshHooks{drive: driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.Data = []byte{0xff}; return m }}})
	if e == nil || stateSnapshot(f) != before {
		t.Fatal("bad refresh contribution rollback")
	}
	_, e = refreshSubsetWithHooks(context.Background(), f, f.IDs(), refreshHooks{result: func(q *Fixture) error { q.configs["A"].ChainKey[0] ^= 1; return nil }})
	if e == nil || stateSnapshot(f) != before {
		t.Fatal("late refresh validation rollback")
	}
	a := refreshMetadata(f, f.IDs())
	changed := fixtureClone(f)
	changed.epoch++
	if bytes.Equal(a, refreshMetadata(changed, changed.IDs())) {
		t.Fatal("epoch missing from binding")
	}
	changed = fixtureClone(f)
	changed.root.ChainCode[0] ^= 1
	if bytes.Equal(a, refreshMetadata(changed, changed.IDs())) {
		t.Fatal("chain code missing from binding")
	}
	if bytes.Equal(a, refreshMetadata(f, []party.ID{"A", "B"})) {
		t.Fatal("membership missing from binding")
	}
}
func TestMPartialCandidateRollbackAndValidation(t *testing.T) {
	f := fixedFixture(t)
	before := stateSnapshot(f)
	targets := []party.ID{"D", "E", "F"}
	for _, failAt := range []int{1, 2, 3} {
		called := 0
		q, e := reshareWithHooks(context.Background(), f, targets, reshareHooks{afterTarget: func(n int, _ *Fixture) error {
			called = n
			if n == failAt {
				return errors.New("injected repair failure")
			}
			return nil
		}})
		if e == nil || q != nil || called != failAt || stateSnapshot(f) != before {
			t.Fatal("partial candidate escape")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	q, e := reshareWithHooks(ctx, f, targets, reshareHooks{afterTarget: func(int, *Fixture) error { cancel(); return ctx.Err() }})
	cancel()
	if e == nil || q != nil || stateSnapshot(f) != before {
		t.Fatal("partial cancel rollback")
	}
	q, e = reshareWithHooks(context.Background(), f, targets, reshareHooks{afterTarget: func(n int, candidate *Fixture) error {
		if n == 3 {
			candidate.root.ChainCode[0] ^= 1
		}
		return nil
	}})
	if e == nil || q != nil || stateSnapshot(f) != before {
		t.Fatal("late candidate metadata rollback")
	}
	q, e = ReshareSameThreshold(context.Background(), f, targets)
	if e != nil {
		t.Fatal(e)
	}
	bad := fixtureClone(q)
	bad.configs["D"].ChainKey[0] ^= 1
	if ValidateReshareResult(context.Background(), f, bad, targets) == nil {
		t.Fatal("wrong reshare metadata accepted")
	}
	insufficient := fixtureClone(f)
	delete(insufficient.configs, "B")
	delete(insufficient.configs, "C")
	if _, e := ReshareSameThreshold(context.Background(), insufficient, targets); e == nil {
		t.Fatal("missing quorum accepted")
	}
	p, _ := DerivePath(f.Root(), []uint32{0, 1})
	o, _ := BuildOutput(p)
	s, e := PrepareSigners(f, p, o)
	if e != nil {
		t.Fatal(e)
	}
	signAll(t, s, f.IDs())
	if stateSnapshot(f) != before {
		t.Fatal("old state mutated")
	}
}

func TestMSerialMaintenanceWithoutOriginalHelpers(t *testing.T) {
	old := fixedFixture(t)
	snapshot := stateSnapshot(old)
	current := old
	for _, targets := range [][]party.ID{{"A", "B", "D"}, {"D", "E", "F"}, {"G", "H", "I"}} {
		next, e := ReshareSameThreshold(context.Background(), current, targets)
		if e != nil {
			t.Fatal(e)
		}
		if next.Root() != old.Root() {
			t.Fatal("serial root changed")
		}
		current = next
	}
	next, e := RefreshFixture(context.Background(), current)
	if e != nil {
		t.Fatal(e)
	}
	if next.Root() != old.Root() || stateSnapshot(old) != snapshot {
		t.Fatal("serial maintenance isolation")
	}
}

func TestRSDKResultNormalization(t *testing.T) {
	f := fixedFixture(t)
	before := stateSnapshot(f)
	makeResults := func() map[party.ID]interface{} {
		m := map[party.ID]interface{}{}
		for _, id := range f.IDs() {
			c := cloneConfig(f.configs[id])
			c.ChainKey = nil
			m[id] = c
		}
		return m
	}
	good := makeResults()
	q, e := normalizeRefreshCandidate(f, f.IDs(), good)
	if e != nil {
		t.Fatal(e)
	}
	if len(good["A"].(*frost.Config).ChainKey) != 0 || !bytes.Equal(q.configs["A"].ChainKey, f.root.ChainCode[:]) {
		t.Fatal("normalization mutated raw result or lost chain code")
	}
	for _, mutate := range []func(map[party.ID]interface{}){
		func(m map[party.ID]interface{}) { m["A"] = 17 }, func(m map[party.ID]interface{}) { m["A"] = (*frost.Config)(nil) }, func(m map[party.ID]interface{}) { delete(m, "B") }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).ChainKey = make([]byte, 31) }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).ChainKey = bytes.Repeat([]byte{1}, 32) }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).ID = "B" }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).Threshold = 2 }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).VerificationShares = nil }, func(m map[party.ID]interface{}) { m["A"].(*frost.Config).VerificationShares.Points["B"] = nil },
	} {
		raw := makeResults()
		mutate(raw)
		if _, e := normalizeRefreshCandidate(f, f.IDs(), raw); e == nil {
			t.Fatal("malformed SDK result normalized")
		}
		if stateSnapshot(f) != before {
			t.Fatal("normalization mutated old state")
		}
	}
}
