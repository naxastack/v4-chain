package keystore

import (
	"crypto/rand"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
	"time"
)

func rootFixture(t *testing.T) (dkg.ActivationCertificate, []*frost.Config) {
	t.Helper()
	m, keys := testkit.Fixture(t, 3)
	m.Operation = manifest.DKG
	m.Limits.ProbeMS = 60000
	auth := make([]dkg.AuthDescriptor, 3)
	for i := range m.Next.Members {
		v := &m.Next.Members[i]
		_, pub, e := crypto.GenerateSecp256k1Key(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		v.DKGAuthPublic, e = pub.Raw()
		if e != nil {
			t.Fatal(e)
		}
		var p [33]byte
		copy(p[:], v.DKGAuthPublic)
		auth[i], e = dkg.SignAuth(m.NetworkID, v.NodeID, v.PeerID, v.IdentityPublic, p, keys[v.Slot])
		if e != nil {
			t.Fatal(e)
		}
	}
	drivers := make([]*adapter.Driver, 3)
	for i := range drivers {
		var e error
		drivers[i], e = adapter.NewDriver(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(drivers[i].Stop)
	}
	closed := map[int]bool{}
	deadline := time.Now().Add(5 * time.Second)
	for len(closed) < 3 {
		if time.Now().After(deadline) {
			t.Fatal("DKG timed out")
		}
		progress := false
		for i, d := range drivers {
			if closed[i] {
				continue
			}
			select {
			case msg, ok := <-d.Outgoing():
				progress = true
				if !ok {
					closed[i] = true
					d.OutputClosed()
					continue
				}
				p, e := d.WrapOutgoing(msg)
				if e != nil {
					t.Fatal(e)
				}
				for j, receiver := range drivers {
					if p.Recipient != 0 && p.Recipient != uint16(j+1) {
						continue
					}
					if e = receiver.Receive(p.Payload, uint16(i+1), p.Recipient); e != nil {
						t.Fatal(e)
					}
				}
			default:
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	cfg := make([]*frost.Config, 3)
	var pub adapter.PublicResult
	for i, d := range drivers {
		var e error
		cfg[i], pub, e = d.Result()
		if e != nil {
			t.Fatal(e)
		}
	}
	root, e := dkg.NewPublicRoot(m, auth, pub)
	if e != nil {
		t.Fatal(e)
	}
	payload, e := dkg.PreparePayload(root)
	if e != nil {
		t.Fatal(e)
	}
	c := dkg.ActivationCertificate{Manifest: m, Auth: auth, Root: root}
	for slot := uint16(1); slot <= 3; slot++ {
		f, e := wire.NewFrame(m, wire.Data, slot, 0, dkg.PreparedPhase, 1, payload, keys[slot])
		if e != nil {
			t.Fatal(e)
		}
		c.Prepared = append(c.Prepared, f)
	}
	return c, cfg
}
func TestRootPrepareVoteRecoverActivateRestart(t *testing.T) {
	c, cfg := rootFixture(t)
	p := home(t)
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e == nil {
		t.Fatal("vote without prepare accepted")
	}
	if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
		t.Fatal("identical prepare not idempotent")
	}
	changedManifest := c.Manifest
	changedManifest.SessionID[0] ^= 1
	changed, e := dkg.NewPublicRoot(changedManifest, c.Auth, adapter.PublicResult{RootPoint: c.Root.RootPoint, ChainCode: c.Root.ChainCode, VerificationShares: c.Root.VerificationShares, CommitmentDigest: c.Root.CommitmentDigest})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Prepare(changed, 1, cfg[0]); e == nil {
		t.Fatal("different candidate accepted")
	}
	if e = s.Activate(c); e == nil {
		t.Fatal("activation without persisted vote accepted")
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[1]); e == nil {
		t.Fatal("foreign local vote accepted")
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e != nil {
		t.Fatal("vote not idempotent")
	}
	_, keys := testkit.Fixture(t, 3)
	alternate, e := wire.NewFrame(c.Manifest, wire.Data, 1, 0, dkg.PreparedPhase, 2, c.Prepared[0].Payload, keys[1])
	if e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, alternate); e == nil {
		t.Fatal("persisted original vote overwritten with new sequence")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Recover(); e != nil {
		t.Fatal(e)
	}
	status, e := s.Status(c.Root.RootID)
	if e != nil || status.State != Uncertain {
		t.Fatal("prepared not made uncertain")
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e == nil {
		t.Fatal("uncertain root resumed network vote")
	}
	if _, e = s.LoadActive(c.Root.RootID, 1); e == nil {
		t.Fatal("uncertain secret exposed as active")
	}
	if e = s.Activate(c); e != nil {
		t.Fatal(e)
	}
	if e = s.Activate(c); e != nil {
		t.Fatal("activation not idempotent")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Recover(); e != nil {
		t.Fatal(e)
	}
	got, e := s.LoadActive(c.Root.RootID, 1)
	if e != nil {
		t.Fatal(e)
	}
	if !got.PrivateShare.Equal(cfg[0].PrivateShare) {
		t.Fatal("local share changed on restart")
	}
	if _, e = s.LoadActive(c.Root.RootID, 2); e == nil {
		t.Fatal("other node identity loaded local share")
	}
	status, e = s.Status(c.Root.RootID)
	if e != nil || status.State != Active || len(status.Certificate) == 0 {
		t.Fatal("active root lost")
	}
}
