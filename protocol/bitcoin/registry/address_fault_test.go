package registry

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"reflect"
	"testing"
)

type addressFaultStore struct {
	kv.Store
	remaining int
	failure   error
}
type addressFaultWriter struct {
	kv.Writer
	owner *addressFaultStore
}

func (s *addressFaultStore) Update(f func(kv.Writer) error) error {
	return s.Store.Update(func(w kv.Writer) error { return f(addressFaultWriter{w, s}) })
}
func (w addressFaultWriter) Put(k, v []byte) error {
	w.owner.remaining--
	if w.owner.remaining == 0 {
		return w.owner.failure
	}
	return w.Writer.Put(k, v)
}
func TestDerivedAddressWriteFailuresRollbackEveryIndex(t *testing.T) {
	for _, finalize := range []bool{false, true} {
		for failAt := 1; failAt <= 9; failAt++ {
			s, p, at := derivedFixture(t)
			d := testPublicDeriver{}
			var a *DerivedBinding
			var err error
			if finalize {
				a, err = RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
				if err != nil {
					t.Fatal(err)
				}
			}
			before, _ := CaptureManifestV2(s)
			failure := errors.New("injected KV write failure")
			f := &addressFaultStore{s, failAt, failure}
			if finalize {
				_, err = FinalizeDerived(f, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, head(), 1, true)
			} else {
				_, err = RequestDerived(f, p.ChainID, []byte("alice"), at, p.Root, d)
			}
			if errors.Is(err, failure) {
				after, _ := CaptureManifestV2(s)
				if !reflect.DeepEqual(before, after) {
					t.Fatal("failed write changed metadata", finalize, failAt)
				}
				got, e := GetDerived(s, []byte("alice"))
				if e != nil {
					t.Fatal(e)
				}
				if (!finalize && got != nil) || (finalize && got.Registration != nil) {
					t.Fatal("partial account write", finalize, failAt)
				}
				if _, err = RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d); err != nil {
					t.Fatal("orphan index prevented retry", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}
func TestDerivedPolicyCapacityPauseAndRebinding(t *testing.T) {
	s, p, at := derivedFixture(t)
	d := testPublicDeriver{}
	if e := ConfigureAddressPolicy(s, p, 1); e != nil {
		t.Fatal(e)
	}
	a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = RequestDerived(s, p.ChainID, []byte("bob"), at, p.Root, d); e != nil {
		t.Fatal(e)
	}
	if e = PauseAddressRegistry(s); e != nil {
		t.Fatal(e)
	}
	before, _ := CaptureManifestV2(s)
	if e = PauseAddressRegistry(s); e != nil {
		t.Fatal(e)
	}
	after, _ := CaptureManifestV2(s)
	if !same(before, after) || !after.Paused || after.SafetyStateVersion != 1 {
		t.Fatal("pause not idempotent", after)
	}
	if _, e = FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, head(), 1, true); !errors.Is(e, ErrNotReady) {
		t.Fatal(e)
	}
	again, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
	if e != nil || !bytes.Equal(a.Script, again.Script) {
		t.Fatal("pause lost permanent binding", e)
	}
	p.Enabled = false
	if e = ConfigureAddressPolicy(s, p, 2); e != nil {
		t.Fatal(e)
	}
	after, _ = CaptureManifestV2(s)
	if !after.Paused {
		t.Fatal("policy update cleared safety latch")
	}
	if _, e = GetDerived(s, []byte("alice")); e != nil {
		t.Fatal("paused query denied", e)
	}
}
func TestPublicRevisionDigestTampering(t *testing.T) {
	s, p, at := derivedFixture(t)
	initial, _ := CaptureManifestV2(s)
	a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, testPublicDeriver{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, testPublicDeriver{}, head(), 1, true); e != nil {
		t.Fatal(e)
	}
	ref, _ := CaptureManifestV2(s)
	page, e := PagePublicRevisions(s, ref, 0, 128)
	if e != nil {
		t.Fatal(e)
	}
	checked := initial
	for _, event := range page.Events {
		checked, e = VerifyPublicRevision(checked, event)
		if e != nil {
			t.Fatal(e)
		}
	}
	if !bytes.Equal(checked.EventDigest, ref.EventDigest) || !bytes.Equal(checked.ControlDigest, ref.ControlDigest) {
		t.Fatal("page digest not continuous")
	}
	for _, kind := range []string{"revision", "kind", "script", "counter", "digest", "binding"} {
		event := page.Events[0]
		event.Script = bytes.Clone(event.Script)
		event.EventDigest = bytes.Clone(event.EventDigest)
		switch kind {
		case "revision":
			event.Revision++
		case "kind":
			event.Kind = 255
		case "script":
			event.Script[2] ^= 1
		case "counter":
			event.ControlCount++
		case "digest":
			event.EventDigest[0] ^= 1
		case "binding":
			event.Binding = a
		}
		if _, e = VerifyPublicRevision(initial, event); e == nil {
			t.Fatal("tampered event accepted", kind)
		}
	}
}
