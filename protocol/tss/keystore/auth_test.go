package keystore

import (
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"testing"
)

func TestIndependentAuthSecretBoundToNetworkNodeAndIdentity(t *testing.T) {
	p := home(t)
	id, e := store.InitIdentity(p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var network [32]byte
	network[0] = 1
	d, e := s.InitAuth(network, "N001", id)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CheckAuth(d, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.InitAuth(network, "N001", id); e == nil {
		t.Fatal("authentication secret overwritten")
	}
	if _, e = s.Auth(network, "N002", id); e == nil {
		t.Fatal("different node decrypted auth secret")
	}
	other := network
	other[0]++
	if _, e = s.Auth(other, "N001", id); e == nil {
		t.Fatal("different network decrypted auth secret")
	}
	d.AuthPublic[1] ^= 1
	if e = s.CheckAuth(d, id); e == nil {
		t.Fatal("different auth descriptor accepted")
	}
}
