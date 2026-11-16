package registry

import (
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"testing"
)

func TestDerivedRegistrationScanStartRoundTrip(t *testing.T) {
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
	m, e := CaptureManifestV2(s)
	if e != nil || m.Revision != 2 {
		t.Fatal(m, e)
	}
	page, e := PagePublicRevisions(s, m, 1, 128)
	if e != nil || len(page.Events) != 1 || page.Events[0].Binding == nil {
		t.Fatal(page, e)
	}
	raw, e := ExportDerivedState(s)
	if e != nil {
		t.Fatal(e)
	}
	dst, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if e = ImportDerivedState(dst, raw); e != nil {
		t.Fatal(e)
	}
	b, e := GetDerived(dst, []byte("alice"))
	if e != nil || b.Registration.ID != a.Registration.ID || b.Registration.ScanStartBlock.Height != a.Registration.ScanStartBlock.Height {
		t.Fatal(b, e)
	}
}
