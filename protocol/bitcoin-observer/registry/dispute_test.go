package registry

import "testing"

func TestScanStartAboveCurrentTipDoesNotDisableOwner(t *testing.T) {
	p := testPage()
	p.Addresses[0].ScanStartBlock.Height = 1
	index, e := NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	a, ok := index.Lookup(p.Controls[0])
	if !ok || a.Recipient != "alice" || a.Status != "Registered" {
		t.Fatal(a, ok)
	}
	p.Addresses[0].Status = "ActivationDisputed"
	if _, e = NewIndex("naxa-test", p); e == nil {
		t.Fatal("removed activation status accepted")
	}
}
