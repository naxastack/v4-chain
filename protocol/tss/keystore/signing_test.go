package keystore

import (
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"testing"
)

func TestSigningReservationIsDurableAndExclusive(t *testing.T) {
	cert, configs := rootFixture(t)
	path := home(t)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Prepare(cert.Root, 1, configs[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.PersistVote(cert.Manifest, cert.Root.RootID, cert.Prepared[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.Activate(cert); err != nil {
		t.Fatal(err)
	}
	root := cert.Root.RootID
	first := [32]byte{1}
	second := [32]byte{2}
	binding := [32]byte{3}
	if err = s.ReserveSign(root, 1, first, binding); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, first, binding); !errors.Is(err, tss.ErrReplay) {
		t.Fatal("reserved session replay accepted")
	}
	if err = s.ReserveSign(root, 1, second, binding); err == nil {
		t.Fatal("concurrent sign accepted")
	}
	if err = s.BeginMaintenance(root, 1, second, binding); err == nil {
		t.Fatal("maintenance raced active sign")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.RecoverOperations(); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, first, binding); !errors.Is(err, tss.ErrReplay) {
		t.Fatal("crashed nonce session resurrected")
	}
	if err = s.ReserveSign(root, 1, second, binding); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishSign(root, second, true); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, second, [32]byte{4}); !errors.Is(err, tss.ErrReplay) {
		t.Fatal("completed session reused with another payload")
	}
	if err = s.BeginMaintenance(root, 1, [32]byte{5}, binding); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, [32]byte{6}, binding); err == nil {
		t.Fatal("sign raced maintenance")
	}
	if err = s.RecoverOperations(); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, [32]byte{7}, binding); err == nil {
		t.Fatal("recovery unlocked uncertain maintenance")
	}
}
func TestSigningReservationRequiresActiveEpoch(t *testing.T) {
	cert, configs := rootFixture(t)
	s, err := Open(home(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := cert.Root.RootID
	session := [32]byte{1}
	binding := [32]byte{2}
	if err = s.ReserveSign(root, 1, session, binding); err == nil {
		t.Fatal("missing root accepted")
	}
	if err = s.Prepare(cert.Root, 1, configs[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 1, session, binding); err == nil {
		t.Fatal("unactivated root accepted")
	}
	if err = s.PersistVote(cert.Manifest, root, cert.Prepared[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.Activate(cert); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(root, 2, session, binding); err == nil {
		t.Fatal("wrong epoch accepted")
	}
	if err = s.ReserveSign(root, 1, [32]byte{}, binding); err == nil {
		t.Fatal("empty session accepted")
	}
	if err = s.FinishSign(root, session, true); err == nil {
		t.Fatal("finish without reservation accepted")
	}
}
