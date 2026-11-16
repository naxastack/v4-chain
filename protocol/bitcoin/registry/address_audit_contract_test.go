package registry

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func TestT02BAuditRejectsManifestHistoryWithUnchangedRowCount(t *testing.T) {
	s, p, at := derivedFixture(t)
	if err := ConfigureAddressPolicy(s, p, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, testPublicDeriver{}); err != nil {
		t.Fatal(err)
	}
	if err := PauseAddressRegistry(s); err != nil {
		t.Fatal(err)
	}
	if _, err := AuditDerivedState(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	// Keep the row count and all counter bounds, but replace a real policy step
	// with a safety step that makes the following historical version decrease.
	if err := s.Update(func(w kv.Writer) error {
		key := manifestV2Key(RegistryManifestV2{PolicyVersion: 2})
		raw, err := w.Get(key)
		if err != nil {
			return err
		}
		var v RegistryManifestV2
		if err = decode(raw, &v); err != nil {
			return err
		}
		if err = w.Delete(key); err != nil {
			return err
		}
		v.PolicyVersion, v.SafetyStateVersion = 1, 1
		return put(w, manifestV2Key(v), v)
	}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := ExportDerivedStateTo(context.Background(), s, &output); err == nil || output.Len() != 0 {
		t.Fatal("invalid manifest sequence exported", err, output.Len())
	}
}

type concurrentAuditWriter struct {
	bytes.Buffer
	once  sync.Once
	start func()
}

func (w *concurrentAuditWriter) Write(p []byte) (int, error) {
	w.once.Do(w.start)
	return w.Buffer.Write(p)
}

func TestT02BAuditExportUsesOneViewAcrossConcurrentUpdate(t *testing.T) {
	s, p, at := derivedFixture(t)
	if _, err := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, testPublicDeriver{}); err != nil {
		t.Fatal(err)
	}
	expected, err := ExportDerivedState(s)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	p.Enabled = false
	w := &concurrentAuditWriter{start: func() {
		go func() {
			close(started)
			done <- ConfigureAddressPolicy(s, p, 1)
		}()
		<-started
	}}
	if err = ExportDerivedStateTo(context.Background(), s, w); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent update did not finish after snapshot release")
	}
	if !bytes.Equal(expected, w.Bytes()) {
		t.Fatal("export mixed old and new policy views")
	}
	after, err := ExportDerivedState(s)
	if err != nil || bytes.Equal(after, expected) {
		t.Fatal("update was not committed independently", err)
	}
}

func TestT02BIndexSpaceAndLegacyCapacityCounts(t *testing.T) {
	q := uint64(MaxDerivedAllocations) - 100
	c := AddressCounts{Requests: q, LegacyEntries: 100, LegacyControls: 128, LegacyRegistrations: 100,
		NextIndex: 1 << 31, Controls: q + 128, Revisions: q + 228}
	if err := ValidateAddressCounts(c); err != nil {
		t.Fatal(err)
	}
	if err := CanAllocateAddress(c); err != ErrCapacity {
		t.Fatal("legacy entries did not consume the unique capacity", err)
	}
	c.NextIndex++
	if err := ValidateAddressCounts(c); err == nil {
		t.Fatal("hardened index space accepted")
	}
}
