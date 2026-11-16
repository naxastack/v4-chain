package types

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	"testing"
)

func committeeFixture() TSSCommittee {
	c := TSSCommittee{Version: 1, WalletId: bytes.Repeat([]byte{1}, 32), BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	for i, id := range []string{"A", "B", "C"} {
		c.Members = append(c.Members, TSSMember{NodeId: id, Slot: uint32(i + 1), PeerId: "peer-" + id, IdentityPublic: bytes.Repeat([]byte{byte(i + 1)}, 32), DkgAuthPublic: append([]byte{2}, bytes.Repeat([]byte{byte(i + 1)}, 32)...), Addresses: []string{"/ip4/127.0.0.1/tcp/10001"}})
	}
	return c
}
func TestTSSCommitteeStructuralValidation(t *testing.T) {
	c := committeeFixture()
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	cases := []func(*TSSCommittee){
		func(c *TSSCommittee) { c.RequiredSigners = 1 },
		func(c *TSSCommittee) { c.Epoch = 1 },
		func(c *TSSCommittee) { c.Status = "Active" },
		func(c *TSSCommittee) { c.Members[1].IdentityPublic = c.Members[0].IdentityPublic },
		func(c *TSSCommittee) { c.Members[1].Slot = 1 },
		func(c *TSSCommittee) { c.BitcoinGenesis = make([]byte, 32) },
	}
	for i, change := range cases {
		c = committeeFixture()
		change(&c)
		if c.Validate() == nil {
			t.Errorf("accepted case %d", i)
		}
	}
}
