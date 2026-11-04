package registry

import "testing"

func TestDisputedCheckpointAboveCurrentTipKeepsPermanentOwner(t *testing.T) {
	p := testPage()
	p.Addresses[0].Status = "ActivationDisputed"
	p.Addresses[0].Checkpoint.Height = 1
	index, e := NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal("shorter selected branch must not discard disputed permanent binding", e)
	}
	owner, ok := index.Lookup(p.Controls[0])
	if !ok || owner.Recipient != "alice" || owner.Status != "ActivationDisputed" {
		t.Fatal(owner, ok)
	}
}
