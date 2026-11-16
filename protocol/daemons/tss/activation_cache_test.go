package tss

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestActivationCacheRequiresVerificationAndBindsEntireTask(t *testing.T) {
	var cache activationCache
	task := types.TSSCeremony{TaskId: bytes.Repeat([]byte{1}, 32), Status: "Active", Operation: "DKG", ActivationCertificate: []byte{1}}
	calls := 0
	reject := false
	verify := func(string, types.TSSCeremony) error {
		calls++
		if reject {
			return ErrLocalRecoveryRequired
		}
		return nil
	}
	if e := cache.reconcile("", task, verify); e != nil {
		t.Fatal(e)
	}
	if e := cache.reconcile("", task, verify); e != nil || calls != 1 {
		t.Fatal("unchanged completed task reopens private store", e, calls)
	}
	changed := task
	changed.Operation = "Unknown"
	reject = true
	if e := cache.reconcile("", changed, verify); !errors.Is(e, ErrLocalRecoveryRequired) || calls != 2 {
		t.Fatal("changed task bypassed verification", e, calls)
	}
	reject = false
	var restarted activationCache
	if e := restarted.reconcile("", task, verify); e != nil || calls != 3 {
		t.Fatal("restart trusted an old process cache", e, calls)
	}
	task.Status = "Authorized"
	if e := cache.reconcile("", task, verify); e != nil || calls != 3 {
		t.Fatal("uncommitted activation reached private store", e, calls)
	}
}
