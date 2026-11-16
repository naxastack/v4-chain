package service

import "testing"

func TestRecoveryAcknowledgementIsTaskScoped(t *testing.T) {
	s := &Service{lastFailed: true, lastFailedID: [32]byte{1}}
	s.AcknowledgeRecovery([32]byte{2})
	if !s.Failed() {
		t.Fatal("unrelated historical activation hid execution failure")
	}
	s.AcknowledgeRecovery([32]byte{1})
	if s.Failed() {
		t.Fatal("verified local recovery remains failed")
	}
}
