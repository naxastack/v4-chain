package tss

import (
	"errors"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"testing"
)

func TestRecoveryFailureIsVisibleInSnapshot(t *testing.T) {
	r, e := New(Config{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	r.publish("observing", errors.Join(ErrLocalRecoveryRequired, core.ErrAuth))
	if got := r.Snapshot(); got.Phase != "recovery_required" || !got.Error {
		t.Fatalf("recovery hidden: %+v", got)
	}
	r.publish("observing", nil)
	if got := r.Snapshot(); got.Phase != "observing" || got.Error {
		t.Fatalf("resolved state not cleared: %+v", got)
	}
}
