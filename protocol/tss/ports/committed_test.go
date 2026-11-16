package ports

import "testing"

func TestInitialCommitteeEpochBoundary(t *testing.T) {
	v := CommittedCommittee{ChainID: "naxa-test", Height: 1, BlockID: [32]byte{1}, Version: 1, Algorithm: "secp256k1-schnorr", Members: []string{"A", "B", "C"}, RequiredSigners: 2, Uninitialized: true}
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
	v.Uninitialized = false
	if v.Validate() == nil {
		t.Fatal("active epoch zero accepted")
	}
	v.Uninitialized = true
	v.Epoch = 1
	if v.Validate() == nil {
		t.Fatal("uninitialized nonzero epoch accepted")
	}
}

func TestCommittedCommitteeValidation(t *testing.T) {
	v := CommittedCommittee{ChainID: "naxa-test", Height: 1, BlockID: [32]byte{1}, Version: 1, Epoch: 1, Algorithm: "secp256k1-schnorr", Members: []string{"A", "B", "C"}, RequiredSigners: 2}
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := []func(*CommittedCommittee){
		func(v *CommittedCommittee) { v.Height = 0 },
		func(v *CommittedCommittee) { v.BlockID = [32]byte{} },
		func(v *CommittedCommittee) { v.RequiredSigners = 0 },
		func(v *CommittedCommittee) { v.RequiredSigners = 4 },
		func(v *CommittedCommittee) { v.Members = []string{"A", "A", "C"} },
		func(v *CommittedCommittee) { v.Algorithm = "unknown" },
	}
	for i, change := range cases {
		c := v
		c.Members = append([]string(nil), v.Members...)
		change(&c)
		if c.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestCommittedCommitteeOwnsMemberSlice(t *testing.T) {
	v := CommittedCommittee{Members: []string{"A", "B", "C"}}
	c := v.Clone()
	c.Members[0] = "changed"
	if v.Members[0] != "A" {
		t.Fatal("mutable committed view alias")
	}
}
