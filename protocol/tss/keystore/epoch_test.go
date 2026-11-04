package keystore

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"testing"
)

func TestEpochCertificateAndDurableActivation(t *testing.T) {
	c, configs := rootFixture(t)
	history := maintenance.History{Initial: c}
	old, err := history.Current()
	if err != nil {
		t.Fatal(err)
	}
	empty := history
	empty.Steps = []maintenance.Certificate{}
	a, err := history.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	b, err := empty.Canonical()
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("empty history has two canonical encodings")
	}
	encoded, _ := json.Marshal(c.Manifest)
	var m manifest.Manifest
	if err = json.Unmarshal(encoded, &m); err != nil {
		t.Fatal(err)
	}
	m.Operation = manifest.Refresh
	m.Old = m.Next
	m.OldEpoch = 1
	m.NextEpoch = 2
	m.RootPoint = bytes.Clone(old.RootPoint[:])
	m.ChainCode = bytes.Clone(old.ChainCode[:])
	m.SessionID[2] = 9
	for i := range m.Participants {
		m.Participants[i].OldDealer = true
		m.Participants[i].OldSlot = m.Participants[i].NextSlot
	}
	next := old
	next.Epoch = 2
	// This is a store/certificate fixture, not a protocol resharing test. The
	// candidate uses already valid shares to isolate activation durability.
	payload, err := maintenance.PreparePayload(m, old, next)
	if err != nil {
		t.Fatal(err)
	}
	_, keys := testkit.Fixture(t, 3)
	cert := maintenance.Certificate{Manifest: m, Old: old, Next: next}
	for i := 1; i <= 3; i++ {
		vote, err := wire.NewFrame(m, wire.Data, uint16(i), 0, maintenance.PreparedPhase, uint32(i), payload, keys[uint16(i)])
		if err != nil {
			t.Fatal(err)
		}
		cert.Prepared = append(cert.Prepared, vote)
	}
	if _, err = cert.Canonical(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*maintenance.Certificate){func(v *maintenance.Certificate) { v.Prepared = v.Prepared[:2] }, func(v *maintenance.Certificate) { v.Prepared[2] = v.Prepared[1] }, func(v *maintenance.Certificate) { v.Prepared[0].Signature[0] ^= 1 }, func(v *maintenance.Certificate) { v.Manifest.NextEpoch++ }, func(v *maintenance.Certificate) { v.Next.ChainCode[0] ^= 1 }} {
		raw, _ := json.Marshal(cert)
		var bad maintenance.Certificate
		json.Unmarshal(raw, &bad)
		mutate(&bad)
		if _, err := bad.Canonical(); err == nil {
			t.Fatal("invalid activation certificate accepted")
		}
	}
	path := home(t)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Prepare(c.Root, 1, configs[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.Activate(c); err != nil {
		t.Fatal(err)
	}
	if err = s.BeginEpoch(m, history, m.Participants[0].NodeID); err != nil {
		t.Fatal(err)
	}
	if err = s.ReserveSign(c.Root.RootID, 1, [32]byte{8}, [32]byte{7}); err == nil {
		t.Fatal("maintenance/signing overlap")
	}
	if err = s.PrepareEpoch(c.Root.RootID, m.SessionID, next, configs[0]); err != nil {
		t.Fatal(err)
	}
	if err = s.PersistEpochVote(c.Root.RootID, m.SessionID, cert.Prepared[0]); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.RecoverEpochs(); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverOperations(); err != nil {
		t.Fatal(err)
	}
	if err = s.ActivateEpoch(cert); err != nil {
		t.Fatal(err)
	}
	if err = s.ActivateEpoch(cert); err != nil {
		t.Fatal("same original certificate not idempotent", err)
	}
	h, cfg, err := s.LoadCurrent(c.Root.RootID, m.Participants[0].NodeID)
	if err != nil || cfg == nil {
		t.Fatal("maintained epoch unavailable", err)
	}
	p, err := h.Current()
	if err != nil || p.Epoch != 2 {
		t.Fatal("wrong active epoch", err)
	}
	if _, err = s.LoadActive(c.Root.RootID, 1); err == nil {
		t.Fatal("old initial API bypassed active epoch")
	}
	if err = s.Activate(c); err == nil {
		t.Fatal("old initial certificate rolled epoch backward")
	}
	if err = s.ReserveSign(c.Root.RootID, 1, [32]byte{5}, [32]byte{6}); err == nil {
		t.Fatal("old epoch signed")
	}
	if err = s.ReserveSign(c.Root.RootID, 2, [32]byte{5}, [32]byte{6}); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishSign(c.Root.RootID, [32]byte{5}, true); err != nil {
		t.Fatal(err)
	}
	status, err := s.CurrentStatus(c.Root.RootID)
	if err != nil || status.State != "active" || status.Blocked {
		t.Fatal("wrong current status", err)
	}
	if _, err = s.Status(c.Root.RootID); err == nil {
		t.Fatal("initial root status misrepresented maintained epoch")
	}
}

func TestRetiredEpochCannotSignOrLoadInitialShare(t *testing.T) {
	c, configs := rootFixture(t)
	h := maintenance.History{Initial: c}
	old, e := h.Current()
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(c.Manifest)
	var m manifest.Manifest
	json.Unmarshal(raw, &m)
	m.Operation = manifest.Reshare
	m.Old = m.Next
	m.OldEpoch = 1
	m.NextEpoch = 2
	m.Next.Members = append([]manifest.Member(nil), m.Next.Members[:2]...)
	m.RootPoint = bytes.Clone(old.RootPoint[:])
	m.ChainCode = bytes.Clone(old.ChainCode[:])
	m.SessionID[4] = 8
	for i := range m.Participants {
		m.Participants[i].OldDealer = true
		m.Participants[i].OldSlot = uint16(i + 1)
		if i == 2 {
			m.Participants[i].NewReceiver = false
			m.Participants[i].NextSlot = 0
		}
	}
	next := old
	next.Epoch = 2
	next.Committee = m.Next
	next.Shares = next.Shares[:2]
	payload, e := maintenance.PreparePayload(m, old, next)
	if e != nil {
		t.Fatal(e)
	}
	_, keys := testkit.Fixture(t, 3)
	cert := maintenance.Certificate{Manifest: m, Old: old, Next: next}
	for slot := uint16(1); slot <= 3; slot++ {
		vote, e := wire.NewFrame(m, wire.Data, slot, 0, maintenance.PreparedPhase, uint32(slot), payload, keys[slot])
		if e != nil {
			t.Fatal(e)
		}
		cert.Prepared = append(cert.Prepared, vote)
	}
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Prepare(c.Root, 3, configs[2]); e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[2]); e != nil {
		t.Fatal(e)
	}
	if e = s.Activate(c); e != nil {
		t.Fatal(e)
	}
	node := m.Participants[2].NodeID
	if e = s.BeginEpoch(m, h, node); e != nil {
		t.Fatal(e)
	}
	if e = s.PrepareEpoch(old.RootID, m.SessionID, next, nil); e != nil {
		t.Fatal(e)
	}
	if e = s.PersistEpochVote(old.RootID, m.SessionID, cert.Prepared[2]); e != nil {
		t.Fatal(e)
	}
	if e = s.ActivateEpoch(cert); e != nil {
		t.Fatal(e)
	}
	status, e := s.CurrentStatus(old.RootID)
	if e != nil || status.State != "retired" || status.Blocked {
		t.Fatal("wrong retired status", e)
	}
	if _, _, e = s.LoadCurrent(old.RootID, node); e == nil {
		t.Fatal("retired local program loaded maintained share")
	}
	if _, e = s.LoadActive(old.RootID, 3); e == nil {
		t.Fatal("retired local program loaded initial share")
	}
	if e = s.ReserveSign(old.RootID, 1, [32]byte{2}, [32]byte{3}); e == nil {
		t.Fatal("retired old epoch signed")
	}
	if e = s.ReserveSign(old.RootID, 2, [32]byte{2}, [32]byte{3}); e == nil {
		t.Fatal("retired new epoch signed")
	}
}

func TestSigningTerminalStorageFailureDoesNotReportCompletion(t *testing.T) {
	c, configs := rootFixture(t)
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Prepare(c.Root, 1, configs[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.Activate(c); e != nil {
		t.Fatal(e)
	}
	if e = s.ReserveSign(c.Root.RootID, 1, [32]byte{4}, [32]byte{5}); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	if e = s.FinishSign(c.Root.RootID, [32]byte{4}, true); e == nil {
		t.Fatal("closed storage accepted signing success")
	}
}
