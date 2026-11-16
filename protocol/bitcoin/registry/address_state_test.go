package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"sync"
	"testing"
)

type testPublicDeriver struct{ fail func(uint32) error }

func (d testPublicDeriver) Derive(root AddressRoot, path []uint32) ([]byte, error) {
	if len(path) != 2 || path[0] != 0 {
		return nil, ErrEvidence
	}
	if d.fail != nil {
		if e := d.fail(path[1]); e != nil {
			return nil, e
		}
	}
	b := append([]byte(nil), root.Point...)
	b = binary.BigEndian.AppendUint32(b, path[1])
	h := sha256.Sum256(b)
	return append([]byte{0x51, 32}, h[:]...), nil
}
func derivedFixture(t *testing.T) (kv.Store, AddressPolicy, Block) {
	s, _, at := fixture(t)
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	genesis := chaincfg.RegressionNetParams.GenesisHash
	root := AddressRoot{WalletID: bytes.Repeat([]byte{1}, 32), RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
	p := AddressPolicy{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: genesis[:], Root: root, GenerationRule: 1, Branch: 0, Enabled: true}
	if err := ConfigureAddressPolicy(s, p, 0); err != nil {
		t.Fatal(err)
	}
	return s, p, at
}
func TestDerivedAddressAtomicAllocation(t *testing.T) {
	s, p, at := derivedFixture(t)
	d := testPublicDeriver{}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	a, e := GetDerived(s, []byte("alice"))
	if e != nil || a == nil || a.AllocationIndex != 0 || a.RequestID != 1 || a.Registration != nil {
		t.Fatal(a, e)
	}
	b, e := RequestDerived(s, p.ChainID, []byte("bob"), at, p.Root, d)
	if e != nil || b.AllocationIndex != 1 {
		t.Fatal(b, e)
	}
	m, e := CaptureManifestV2(s)
	if e != nil || m.Revision != 2 || m.ControlCount != 2 || m.RegistrationCount != 0 {
		t.Fatal(m, e)
	}
	a.Script[2] ^= 1
	stored, _ := GetDerived(s, []byte("alice"))
	if bytes.Equal(a.Script, stored.Script) {
		t.Fatal("caller modified durable state")
	}
	registered, e := FinalizeDerived(s, p.ChainID, []byte("alice"), stored.RequestID, at, p.Root, d, head(), 1, true)
	if e != nil || registered.Registration == nil || registered.Registration.ID != 1 {
		t.Fatal(registered, e)
	}
	again, e := FinalizeDerived(s, p.ChainID, []byte("alice"), stored.RequestID, at, p.Root, d, nil, 0, false)
	if e != nil || !same(again, registered) {
		t.Fatal("idempotent finalize changed state", e)
	}
	found, e := LookupDerived(s, registered.Script)
	if e != nil || !bytes.Equal(found.Recipient, []byte("alice")) {
		t.Fatal(found, e)
	}
	control, e := ControlledDerived(s, b.Script)
	if e != nil || !control {
		t.Fatal("pending script missing from control domain", e)
	}
	found, e = LookupDerived(s, b.Script)
	if e != nil || found != nil {
		t.Fatal("pending address exposed as registered", e)
	}
}
func TestDerivedAddressFailureRollbackAndRootBinding(t *testing.T) {
	s, p, at := derivedFixture(t)
	ioerr := errors.New("deriver unavailable")
	d := testPublicDeriver{fail: func(i uint32) error {
		if i < 2 {
			return ErrInvalidIndexCandidate
		}
		return ioerr
	}}
	before, _ := CaptureManifestV2(s)
	if _, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d); !errors.Is(e, ioerr) {
		t.Fatal(e)
	}
	after, _ := CaptureManifestV2(s)
	if !same(before, after) {
		t.Fatal("failed allocation changed manifest")
	}
	d.fail = func(i uint32) error {
		if i < 2 {
			return ErrInvalidIndexCandidate
		}
		return nil
	}
	a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
	if e != nil || a.AllocationIndex != 2 || a.RequestID != 1 {
		t.Fatal(a, e)
	}
	if _, e = FinalizeDerived(s, p.ChainID, []byte("mallory"), a.RequestID, at, p.Root, d, head(), 1, true); e == nil {
		t.Fatal("recipient replaced")
	}
	if _, e = FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, nil, 1, false); !errors.Is(e, ErrNotReady) {
		t.Fatal(e)
	}
	p.Root.Point[0] = 3
	if e = ConfigureAddressPolicy(s, p, 1); !errors.Is(e, ErrConflict) {
		t.Fatal("allocated root rebound", e)
	}
	unchanged, _ := GetDerived(s, []byte("alice"))
	if unchanged.Registration != nil {
		t.Fatal("failed finalize persisted")
	}
}
func TestDerivedAddressBoundedSkippingAndMaintenance(t *testing.T) {
	s, p, at := derivedFixture(t)
	fail := testPublicDeriver{fail: func(uint32) error { return ErrInvalidIndexCandidate }}
	if _, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, fail); !errors.Is(e, ErrDerivationBlocked) {
		t.Fatal(e)
	}
	d := testPublicDeriver{}
	a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
	if e != nil || a.AllocationIndex != 0 {
		t.Fatal(a, e)
	}
	p.Root.Epoch = 2
	b, e := FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, head(), 1, true)
	if e != nil || b.InitialKeyEpoch != 1 || !bytes.Equal(a.Script, b.Script) {
		t.Fatal("maintenance changed permanent address", e)
	}
}
func TestDerivedAddressPagedScaleAndPinnedManifest(t *testing.T) {
	s, p, at := derivedFixture(t)
	d := testPublicDeriver{}
	empty, e := CaptureManifestV2(s)
	if e != nil || empty.Revision != 0 {
		t.Fatal(empty, e)
	}
	for i := 0; i < 1024; i++ {
		owner := []byte(fmt.Sprintf("account-%04d", i))
		a, e := RequestDerived(s, p.ChainID, owner, at, p.Root, d)
		if e != nil {
			t.Fatal(i, e)
		}
		if _, e = FinalizeDerived(s, p.ChainID, owner, a.RequestID, at, p.Root, d, head(), 1, true); e != nil {
			t.Fatal(i, e)
		}
	}
	ref, e := CaptureManifestV2(s)
	if e != nil || ref.Revision != 2048 || ref.ControlCount != 1024 || ref.RegistrationCount != 1024 {
		t.Fatal(ref, e)
	}
	if _, e = RequestDerived(s, p.ChainID, []byte("later"), at, p.Root, d); e != nil {
		t.Fatal(e)
	}
	cursor := uint64(0)
	events := 0
	for cursor < ref.Revision {
		page, e := PagePublicRevisions(s, ref, cursor, 128)
		if e != nil || len(page.Events) == 0 {
			t.Fatal(e)
		}
		for _, v := range page.Events {
			if v.Revision != cursor+1 {
				t.Fatal("revision gap")
			}
			cursor = v.Revision
			events++
		}
	}
	if events != 2048 {
		t.Fatal(events)
	}
	if _, e = PagePublicRevisions(s, ref, ref.Revision+1, 128); e == nil {
		t.Fatal("invalid cursor accepted")
	}
	bad := ref
	bad.EventDigest[0] ^= 1
	if _, e = PagePublicRevisions(s, bad, 0, 128); e == nil {
		t.Fatal("forged manifest accepted")
	}

	snapshot, e := ExportDerivedState(s)
	if e != nil {
		t.Fatal(e)
	}
	if len(snapshot) <= MaxSnapshotBytes {
		t.Fatal("scale did not cross the legacy export budget")
	}
	target, _, _ := fixture(t)
	if e = ImportDerivedState(target, snapshot); e != nil {
		t.Fatal(e)
	}
	restored, e := ExportDerivedState(target)
	if e != nil || !bytes.Equal(snapshot, restored) {
		t.Fatal("scale snapshot changed on restore", e)
	}
}

func TestDerivedAddressPersistentCorruptionFailsClosed(t *testing.T) {
	for _, kind := range []string{"root", "request-index", "registration-index", "checkpoint"} {
		t.Run(kind, func(t *testing.T) {
			s, p, at := derivedFixture(t)
			d := testPublicDeriver{}
			a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
			if e != nil {
				t.Fatal(e)
			}
			a, e = FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, head(), 1, true)
			if e != nil {
				t.Fatal(e)
			}
			e = s.Update(func(w kv.Writer) error {
				switch kind {
				case "root":
					a.RootID = bytes.Repeat([]byte{9}, 32)
				case "request-index":
					return w.Put(addressSequenceKey("request", a.RequestID), []byte("bob"))
				case "registration-index":
					return w.Put(addressKey("registered-script", a.Script), []byte("bob"))
				case "checkpoint":
					a.Registration.ScanStartBlock.Hash = nil
				}
				b, _ := json.Marshal(a)
				return w.Put(addressKey("account", a.Recipient), b)
			})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = GetDerived(s, []byte("alice")); !errors.Is(e, ErrState) {
				t.Fatal("corruption accepted", kind, e)
			}
		})
	}
}
