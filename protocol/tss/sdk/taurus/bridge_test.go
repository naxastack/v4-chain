package taurus_test

import (
	"bytes"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"testing"
	"time"
)

type echoLog struct {
	fail    bool
	entries map[[32]byte][32]byte
}

func (j *echoLog) RecordEcho(_ [32]byte, k, v [32]byte) error {
	if j.fail {
		return errors.New("injected journal failure")
	}
	if old, ok := j.entries[k]; ok && old != v {
		return tss.ErrConflict
	}
	j.entries[k] = v
	return nil
}

// This runs the native SDK through the REAL signed certificate protocol, not
// through a test-only assertion that public messages were certified.
func TestBridgeAllMemberCertifiedDKG(t *testing.T) {
	for _, tc := range []struct{ n, threshold int }{{3, 2}, {3, 3}, {4, 2}, {4, 3}} {
		t.Run(string(rune('0'+tc.n))+"-"+string(rune('0'+tc.threshold)), func(t *testing.T) {
			m := fixture(t)
			base, keys := testkit.Fixture(t, tc.n)
			base.Operation = manifest.DKG
			base.Limits.ProbeMS = 60000
			base.Next.RequiredSigners = uint16(tc.threshold)
			for i := range base.Next.Members {
				base.Next.Members[i].DKGAuthPublic = m.Next.Members[i%3].DKGAuthPublic
			}
			// Four members need distinct authentication points.
			if tc.n == 4 {
				extra := fixture(t)
				base.Next.Members[3].DKGAuthPublic = extra.Next.Members[0].DKGAuthPublic
			}
			m = base
			bridges := make([]*adapter.Bridge, tc.n)
			journals := make([]*echoLog, tc.n)
			var privateFrames, certificates []wire.Frame
			for i := range bridges {
				slot := uint16(i + 1)
				key := keys[slot]
				seq := uint32(0)
				next := func() uint32 { seq++; return seq }
				journals[i] = &echoLog{entries: map[[32]byte][32]byte{}}
				b, e := adapter.NewBridge(m, slot, key, journals[i], next)
				if e != nil {
					t.Fatal(e)
				}
				bridges[i] = b
				t.Cleanup(b.Driver().Stop)
			}
			queue := []wire.Frame{}
			closed := map[int]bool{}
			deadline := time.Now().Add(10 * time.Second)
			publicDelivered := 0
			privateDelivered := 0
			deliveryTurn := 0
			for len(closed) < tc.n || len(queue) > 0 {
				if time.Now().After(deadline) {
					t.Fatal("certified DKG timed out")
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
						out, e := b.Outgoing(msg)
						if e != nil {
							t.Fatal(e)
						}
						queue = append(queue, out...)
					default:
					}
				}
				if len(queue) > 0 {
					progress = true
					// Deliberately alternate FIFO/LIFO: echoes may precede their
					// statement and future-round/private input may arrive early.
					index := 0
					if deliveryTurn%2 == 1 {
						index = len(queue) - 1
					}
					deliveryTurn++
					f := queue[index]
					queue = append(queue[:index], queue[index+1:]...)
					if f.Header.Kind == wire.Certificate {
						certificates = append(certificates, f)
					}
					if f.Header.Kind == wire.Data && f.Header.RecipientSlot != 0 {
						privateFrames = append(privateFrames, f)
					}
					for i, b := range bridges {
						if f.Header.SenderSlot == uint16(i+1) {
							continue
						}
						if f.Header.RecipientSlot != 0 && f.Header.RecipientSlot != uint16(i+1) {
							continue
						}
						if f.Header.Kind == wire.Certificate {
							badPayload := bytes.Clone(f.Payload)
							badPayload[len(badPayload)-1] ^= 1
							bad, e := wire.NewFrame(m, wire.Certificate, f.Header.SenderSlot, 0, f.Header.Phase, f.Header.Sequence, badPayload, keys[f.Header.SenderSlot])
							if e != nil {
								t.Fatal(e)
							}
							if _, e = b.Receive(bad); e == nil {
								t.Fatal("valid outer signer concealed bad embedded signature")
							}
						}
						out, e := b.Receive(f)
						if e != nil {
							t.Fatal(e)
						}
						queue = append(queue, out...)
						if f.Header.Kind == wire.Certificate || f.Header.Kind == wire.Data && f.Header.RecipientSlot != 0 {
							duplicate, e := b.Receive(f)
							if e != nil || len(duplicate) != 0 {
								t.Fatal("logical replay changed delivery")
							}
						}
						if f.Header.Kind == wire.Certificate {
							publicDelivered++
						}
						if f.Header.Kind == wire.Data && f.Header.RecipientSlot != 0 {
							privateDelivered++
						}
					}
				}
				if !progress {
					time.Sleep(time.Millisecond)
				}
			}
			var first adapter.PublicResult
			for i, b := range bridges {
				_, pub, e := b.Driver().Result()
				if e != nil {
					t.Fatal(e)
				}
				if i > 0 && (pub.RootPoint != first.RootPoint || pub.ChainCode != first.ChainCode || pub.CommitmentDigest != first.CommitmentDigest) {
					t.Fatal("root disagreement")
				}
				first = pub
			}
			if publicDelivered == 0 || privateDelivered != tc.n*(tc.n-1) {
				t.Fatal("missing certificate or private route")
			}
			for _, private := range privateFrames {
				for _, cert := range certificates {
					if bytes.Contains(cert.Payload, private.Payload) {
						t.Fatal("private SDK contribution leaked into public certificate")
					}
				}
				for _, j := range journals {
					for _, digest := range j.entries {
						if digest == private.Hash() {
							t.Fatal("private frame digest persisted to public echo journal")
						}
					}
				}
			}
		})
	}
}

func TestBridgeJournalFailureCannotProduceEcho(t *testing.T) {
	m := fixture(t)
	_, keys := testkit.Fixture(t, 3)
	seq := uint32(0)
	b, e := adapter.NewBridge(m, 1, keys[1], &echoLog{fail: true}, func() uint32 { seq++; return seq })
	if e != nil {
		t.Fatal(e)
	}
	defer b.Driver().Stop()
	select {
	case msg := <-b.Driver().Outgoing():
		out, e := b.Outgoing(msg)
		if e == nil || len(out) != 0 {
			t.Fatal("journal failure emitted signed output")
		}
	case <-time.After(time.Second):
		t.Fatal("no SDK output")
	}
}
