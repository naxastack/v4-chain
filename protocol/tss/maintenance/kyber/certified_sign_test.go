package kyber

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	btcwire "github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"testing"
	"time"
)

type certificateLog map[[32]byte][32]byte

func (l certificateLog) RecordEcho(_ [32]byte, k, v [32]byte) error {
	if old, ok := l[k]; ok && old != v {
		return tss.ErrConflict
	}
	l[k] = v
	return nil
}

func TestCertifiedSigningSelectedSubset(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	m, _, _ := driverManifest(t, ctx, []int{0, 1, 2}, 2, []int{0, 1, 2})
	m.Operation = manifest.Sign
	m.NextEpoch = m.OldEpoch
	m.Signers = []uint16{1, 3}
	m.Path = []uint32{0, 9}
	derived, err := bitcoin.DerivePath(bitcoin.PublicRoot{Point: ctx.RootPoint, ChainCode: ctx.ChainCode}, m.Path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := bitcoin.BuildOutput(derived)
	if err != nil {
		t.Fatal(err)
	}
	payment, err := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: btcwire.OutPoint{Hash: chainhash.Hash{7}, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if err != nil {
		t.Fatal(err)
	}
	m.Payment, err = bitcoin.EncodePaymentRequest(payment)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := bitcoin.PaymentHash(payment)
	if err != nil {
		t.Fatal(err)
	}
	m.MessageDigest = msg[:]
	m.Participants = []manifest.RoleMember{{RouteSlot: 1, NodeID: m.Old.Members[0].NodeID, OldDealer: true, OldSlot: 1}, {RouteSlot: 2, NodeID: m.Old.Members[2].NodeID, OldDealer: true, OldSlot: 3}}
	if err := m.ValidateTransport(); err != nil {
		t.Fatal(err)
	}
	if err := m.ValidateRuntime(); err == nil {
		t.Fatal("generic worker admitted unfinished operation")
	}
	bad := m
	bad.Signers = []uint16{1}
	if err := bad.Validate(); err == nil {
		t.Fatal("below threshold accepted")
	}
	_, keys := testkit.Fixture(t, 8)
	for _, edit := range []func(*manifest.Manifest){
		func(b *manifest.Manifest) { b.Payment = nil },
		func(b *manifest.Manifest) { b.Payment = append(bytes.Clone(b.Payment), ' ') },
		func(b *manifest.Manifest) { b.MessageDigest = bytes.Clone(b.MessageDigest); b.MessageDigest[0] ^= 1 },
		func(b *manifest.Manifest) { b.Path = []uint32{0, 8} },
	} {
		bad := m
		edit(&bad)
		if h, _, _, e := adapter.NewSigningSession(bad, 1, configs[0], [32]byte{7}); e == nil {
			h.Stop()
			t.Fatal("unverified payment accepted")
		}
	}
	before, _ := m.Digest()
	changed := m
	changed.Payment = bytes.Clone(m.Payment)
	changed.Payment[0] ^= 1
	after, _ := changed.Digest()
	if before == after {
		t.Fatal("payment not committed by manifest")
	}
	// Distinct registered root contexts cannot share an SDK transcript, even if
	// their public key/chain code happen to be equal.
	h1, c1, _, err := adapter.NewSigningSession(m, 1, configs[0], [32]byte{7})
	if err != nil {
		t.Fatal(err)
	}
	defer h1.Stop()
	h2, c2, _, err := adapter.NewSigningSession(m, 1, configs[0], [32]byte{8})
	if err != nil {
		t.Fatal(err)
	}
	defer h2.Stop()
	firstMessage := <-h1.Listen()
	rawMessage, err := c1.Encode(firstMessage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c2.Decode(rawMessage, 1, 0); err == nil {
		t.Fatal("cross-root SDK transcript accepted")
	}
	if h, _, _, err := adapter.NewSigningSession(m, 1, configs[0], [32]byte{}); err == nil {
		h.Stop()
		t.Fatal("empty root context accepted")
	}
	bridges := make([]*adapter.Bridge, 2)
	for i, oldSlot := range []uint16{1, 3} {
		seq := uint32(0)
		next := func() uint32 { seq++; return seq }
		b, err := adapter.NewSigningBridge(m, uint16(i+1), keys[oldSlot], certificateLog{}, next, configs[oldSlot-1], [32]byte{7})
		if err != nil {
			t.Fatal(err)
		}
		bridges[i] = b
		t.Cleanup(b.Driver().Stop)
	}
	queue := []wire.Frame{}
	closed := map[int]bool{}
	deadline := time.Now().Add(10 * time.Second)
	turn := 0
	certs := 0
	for len(closed) < len(bridges) || len(queue) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("certified signing timeout")
		}
		progress := false
		for i, b := range bridges {
			if closed[i] {
				continue
			}
			select {
			case msg, ok := <-b.Driver().Outgoing():
				progress = true
				if !ok {
					closed[i] = true
					b.Driver().OutputClosed()
					continue
				}
				frames, err := b.Outgoing(msg)
				if err != nil {
					t.Fatal(err)
				}
				queue = append(queue, frames...)
			default:
			}
		}
		if len(queue) > 0 {
			progress = true
			index := 0
			if turn%2 == 1 {
				index = len(queue) - 1
			}
			turn++
			f := queue[index]
			queue = append(queue[:index], queue[index+1:]...)
			if f.Header.Kind == wire.Certificate {
				certs++
			}
			for i, b := range bridges {
				if uint16(i+1) == f.Header.SenderSlot {
					continue
				}
				frames, err := b.Receive(f)
				if err != nil {
					t.Fatal(err)
				}
				queue = append(queue, frames...)
				if f.Header.Kind == wire.Certificate {
					again, err := b.Receive(f)
					if err != nil || len(again) != 0 {
						t.Fatal("certificate duplicate not idempotent")
					}
				}
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	var first []byte
	for _, b := range bridges {
		sig, out, err := b.Driver().SigningResult()
		if err != nil {
			t.Fatal(err)
		}
		if !taproot.PublicKey(out.Key[:]).Verify(sig, m.MessageDigest) {
			t.Fatal("invalid signature")
		}
		if first != nil && !bytes.Equal(first, sig) {
			t.Fatal("signature disagreement")
		}
		first = sig
	}
	if certs == 0 {
		t.Fatal("no real certificate produced")
	}
}
