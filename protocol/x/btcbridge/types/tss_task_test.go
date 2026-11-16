package types

import (
	"bytes"
	"testing"
)

func TestTSSAuthorizationCannotSupplyExecutionResults(t *testing.T) {
	next := committeeFixture()
	task := TSSCeremony{TaskId: bytes.Repeat([]byte{1}, 32), SessionId: bytes.Repeat([]byte{2}, 32), WalletId: next.WalletId, Operation: "DKG", Next: &next, Manifest: []byte{1}, ValidFromHeight: 1, ValidUntilHeight: 20}
	if e := task.ValidateAuthorization(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*TSSCeremony){
		func(v *TSSCeremony) { v.Sequence = 1 }, func(v *TSSCeremony) { v.Status = "Active" },
		func(v *TSSCeremony) { v.ActivationCertificate = []byte{1} }, func(v *TSSCeremony) { v.ValidUntilHeight = 0 },
		func(v *TSSCeremony) { v.Operation = "Sign" }, func(v *TSSCeremony) { v.Manifest = make([]byte, 65537) },
	} {
		bad := task
		change(&bad)
		if bad.ValidateAuthorization() == nil {
			t.Fatal("invalid task accepted")
		}
	}
}
